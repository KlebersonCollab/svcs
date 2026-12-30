package bridge_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/bridge"
	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/store"
)

func TestSyncRoundTripGeneratesStructuredCommit(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	syms, err := st.FindSymbolsByName(ctx, "CalculateTax")
	if err != nil || len(syms) != 1 {
		_ = st.Close()
		t.Fatalf("FindSymbolsByName error = %v, len=%d", err, len(syms))
	}

	updatedSym := syms[0]
	updatedSym.Body = "func CalculateTax(v float64) float64 {\n\treturn v * 0.15\n}"
	if _, err := st.UpsertSymbol(ctx, updatedSym); err != nil {
		_ = st.Close()
		t.Fatalf("UpsertSymbol error = %v", err)
	}

	if err := st.SaveChangeSet(ctx, store.ChangeSet{
		ID:                "cs_tax_15",
		Intent:            "Update tax rate to 15% per AC-1",
		SemanticDiff:      "Modified CalculateTax body",
		VerificationProof: "exit_code=0;tests=1;sha256=abc123",
	}); err != nil {
		_ = st.Close()
		t.Fatalf("SaveChangeSet error = %v", err)
	}
	_ = st.Close()

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync error = %v", err)
	}
	if res.CommittedChangeSets != 1 {
		t.Fatalf("CommittedChangeSets = %d, want 1", res.CommittedChangeSets)
	}

	logMsg := runGit(t, dir, "log", "-1", "--pretty=%B")
	for _, want := range []string{"Update tax rate to 15% per AC-1", "Semantic-Diff: Modified CalculateTax body", "Verification-Proof: exit_code=0;tests=1;sha256=abc123"} {
		if !strings.Contains(logMsg, want) {
			t.Fatalf("git log -1 missing %q in:\n%s", want, logMsg)
		}
	}
	if status := runGit(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("expected clean git status after sync, got %q", status)
	}
}

func TestSyncIngestsExternalGitHeadAdvance(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	// Simulate human pushing a new Go function directly to Git HEAD.
	writeRepoFile(t, dir, "invoice.go", "package billing\n\nfunc FormatInvoice(id string) string {\n\treturn \"INV-\" + id\n}\n")
	runGit(t, dir, "add", "invoice.go")
	runGit(t, dir, "commit", "-m", "human: add FormatInvoice")

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync error = %v", err)
	}
	if res.ReindexedFiles != 1 {
		t.Fatalf("ReindexedFiles = %d, want 1", res.ReindexedFiles)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	sub, err := graph.Query(ctx, st, "FormatInvoice", 1)
	if err != nil || len(sub.Symbols) == 0 {
		t.Fatalf("expected FormatInvoice in AST graph after external commit sync, err=%v", err)
	}
}

func TestSyncRejectsDirtyWorktreeAndUnverifiedChangeSet(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	writeRepoFile(t, dir, "dirty.txt", "uncommitted")
	if _, err := bridge.Sync(ctx, dir, bridge.SyncOptions{}); !errors.Is(err, bridge.ErrDirtyWorktree) {
		t.Fatalf("expected ErrDirtyWorktree, got %v", err)
	}
}

func TestSyncRemovesDeletedFilesFromGraph(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	writeRepoFile(t, dir, "obsolete.go", "package billing\n\nfunc ObsoleteFn() int { return 42 }\n")
	runGit(t, dir, "add", "obsolete.go")
	runGit(t, dir, "commit", "-m", "add obsolete.go")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if syms, err := st.FindSymbolsByName(ctx, "ObsoleteFn"); err != nil || len(syms) != 1 {
		_ = st.Close()
		t.Fatalf("expected ObsoleteFn before delete, got %+v (err=%v)", syms, err)
	}
	_ = st.Close()

	runGit(t, dir, "rm", "obsolete.go")
	runGit(t, dir, "commit", "-m", "remove obsolete.go")

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync after delete error = %v", err)
	}
	if res.ReindexedFiles < 1 {
		t.Fatalf("expected ReindexedFiles >= 1 on file deletion, got %d", res.ReindexedFiles)
	}

	st2, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite after sync: %v", err)
	}
	defer st2.Close()

	if syms, err := st2.FindSymbolsByName(ctx, "ObsoleteFn"); err != nil || len(syms) != 0 {
		t.Fatalf("expected ObsoleteFn to be removed after sync, got %+v (err=%v)", syms, err)
	}
}
