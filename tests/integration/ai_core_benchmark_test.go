package integration_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/mcp"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

type benchEnv struct {
	repoRoot string
	st       store.Store
	mgr      *namespace.Manager
	srv      *mcp.Server
	goFiles  []string
}

func setupRepoBenchEnv(tb testing.TB) *benchEnv {
	tb.Helper()
	ctx := context.Background()

	wd, err := os.Getwd()
	if err != nil {
		tb.Fatalf("Getwd error = %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))
	internalDir := filepath.Join(repoRoot, "internal")

	dbDir := tb.TempDir()
	st, err := store.OpenSQLite(ctx, filepath.Join(dbDir, "svcs.db"))
	if err != nil {
		tb.Fatalf("OpenSQLite error = %v", err)
	}
	tb.Cleanup(func() { _ = st.Close() })

	mgr, err := namespace.OpenManager(ctx, filepath.Join(dbDir, "ns.db"), st)
	if err != nil {
		tb.Fatalf("OpenManager error = %v", err)
	}
	tb.Cleanup(func() { _ = mgr.Close() })

	var goFiles []string
	err = filepath.WalkDir(internalDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return walkErr
		}
		rel, _ := filepath.Rel(repoRoot, path)
		relSlash := filepath.ToSlash(rel)
		src, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if _, idxErr := graph.IndexFile(ctx, st, relSlash, src); idxErr != nil && idxErr != parser.ErrUnsupportedLanguage {
			return idxErr
		}
		goFiles = append(goFiles, path)
		return nil
	})
	if err != nil {
		tb.Fatalf("WalkDir(internal) error = %v", err)
	}

	srv := mcp.NewServerWithOptions(st, mgr, nil, mcp.ServerOptions{RepoDir: repoRoot})
	return &benchEnv{
		repoRoot: repoRoot,
		st:       st,
		mgr:      mgr,
		srv:      srv,
		goFiles:  goFiles,
	}
}

func TestAICoreBenchmarkMetrics(t *testing.T) {
	ctx := context.Background()
	env := setupRepoBenchEnv(t)

	targets := []string{"CommitChangeSet", "VerifyNamespace", "QueryWithOptions", "Simulate", "IndexFile"}

	var rawFileBytes, fullBytes, hybridBytes, skelBytes int
	var rawTime, fullTime, hybridTime, skelTime time.Duration

	for _, symName := range targets {
		t0 := time.Now()
		subFull, err := graph.QueryWithOptions(ctx, env.st, symName, graph.QueryOptions{Depth: 1, View: "full"})
		fullTime += time.Since(t0)
		if err != nil {
			t.Fatalf("Query(full, %s) error = %v", symName, err)
		}
		bFull, _ := json.Marshal(subFull)
		fullBytes += len(bFull)

		t1 := time.Now()
		subHyb, err := graph.QueryWithOptions(ctx, env.st, symName, graph.QueryOptions{Depth: 1, View: "hybrid"})
		hybridTime += time.Since(t1)
		if err != nil {
			t.Fatalf("Query(hybrid, %s) error = %v", symName, err)
		}
		bHyb, _ := json.Marshal(subHyb)
		hybridBytes += len(bHyb)

		t2 := time.Now()
		subSkel, err := graph.QueryWithOptions(ctx, env.st, symName, graph.QueryOptions{Depth: 1, View: "skeleton"})
		skelTime += time.Since(t2)
		if err != nil {
			t.Fatalf("Query(skeleton, %s) error = %v", symName, err)
		}
		bSkel, _ := json.Marshal(subSkel)
		skelBytes += len(bSkel)

		// Traditional baseline: read every unique file referenced in the subgraph.
		t3 := time.Now()
		seenFiles := make(map[string]bool)
		for _, s := range subFull.Symbols {
			if seenFiles[s.FilePath] {
				continue
			}
			seenFiles[s.FilePath] = true
			if data, err := os.ReadFile(filepath.Join(env.repoRoot, filepath.FromSlash(s.FilePath))); err == nil {
				rawFileBytes += len(data)
			}
		}
		rawTime += time.Since(t3)
	}

	if hybridBytes >= rawFileBytes || skelBytes >= hybridBytes || hybridBytes >= fullBytes {
		t.Fatalf("expected skel < hybrid < full < rawFileBytes, got skel=%d hybrid=%d full=%d raw=%d",
			skelBytes, hybridBytes, fullBytes, rawFileBytes)
	}

	// Search benchmark: FTS5 graph_search vs linear file-scan grep.
	tGrep := time.Now()
	grepHits := 0
	for _, p := range env.goFiles {
		data, err := os.ReadFile(p)
		if err == nil && strings.Contains(string(data), "ComputeOverlayHash") {
			grepHits++
		}
	}
	grepDur := time.Since(tGrep)

	tFTS := time.Now()
	ftsRes, err := graph.Search(ctx, env.st, graph.SearchOptions{Query: "ComputeOverlayHash", Scope: "symbols", Limit: 20})
	ftsDur := time.Since(tFTS)
	if err != nil || len(ftsRes.Symbols) == 0 {
		t.Fatalf("FTS5 search failed: err=%v hits=%d (grepHits=%d)", err, len(ftsRes.Symbols), grepHits)
	}

	// PTC benchmark: 1 svcs_exec call vs 3 sequential MCP calls.
	tPTC := time.Now()
	ptcArgs, _ := json.Marshal(map[string]any{
		"code": `
			var found = svcs.graph_search({query: "CommitChangeSet", scope: "symbols"});
			var q = svcs.graph_query({symbol: found.symbols[0].id, depth: 1, view: "skeleton"});
			var imp = svcs.impact_analyze({symbol: found.symbols[0].id});
			return { symbols: q.Symbols.length, callers: imp.direct_callers.length };
		`,
	})
	rawPTC := env.srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"svcs_exec","arguments":`+string(ptcArgs)+`}}`))
	ptcDur := time.Since(tPTC)
	var ptcResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(rawPTC, &ptcResp); err != nil || ptcResp.Error != nil || ptcResp.Result.IsError {
		t.Fatalf("svcs_exec failed: err=%v rpc=%+v res=%+v", err, ptcResp.Error, ptcResp.Result)
	}

	t.Logf("BENCH_CONTEXT: files=%d rawBytes=%d (~%d tok, %v) fullBytes=%d (~%d tok, %v) hybridBytes=%d (~%d tok, %v) skelBytes=%d (~%d tok, %v)",
		len(env.goFiles),
		rawFileBytes, rawFileBytes/4, rawTime,
		fullBytes, fullBytes/4, fullTime,
		hybridBytes, hybridBytes/4, hybridTime,
		skelBytes, skelBytes/4, skelTime,
	)
	t.Logf("BENCH_SEARCH: grep=%v (hits=%d) fts5=%v (hits=%d)", grepDur, grepHits, ftsDur, len(ftsRes.Symbols))
	t.Logf("BENCH_PTC: 1-call svcs_exec=%v payloadBytes=%d", ptcDur, len(ptcResp.Result.Content[0].Text))
}

func BenchmarkAICore_QueryHybrid(b *testing.B) {
	ctx := context.Background()
	env := setupRepoBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := graph.QueryWithOptions(ctx, env.st, "CommitChangeSet", graph.QueryOptions{Depth: 1, View: "hybrid"}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAICore_SearchFTS5(b *testing.B) {
	ctx := context.Background()
	env := setupRepoBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := graph.Search(ctx, env.st, graph.SearchOptions{Query: "ComputeOverlayHash", Scope: "symbols", Limit: 20}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAICore_PTCExec(b *testing.B) {
	ctx := context.Background()
	env := setupRepoBenchEnv(b)
	req := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"svcs_exec","arguments":{"code":"var s = svcs.graph_search({query:'CommitChangeSet',scope:'symbols'}); var q = svcs.graph_query({symbol:s.symbols[0].id,depth:1,view:'skeleton'}); return q.Symbols.length;"}}}`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		raw := env.srv.HandleRaw(ctx, req)
		if len(raw) == 0 {
			b.Fatal("empty response")
		}
	}
}
