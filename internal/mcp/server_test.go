package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

type stubHistoryProvider struct {
	records map[string][]store.ChangeSet
}

func (s *stubHistoryProvider) Why(_ context.Context, target string) ([]store.ChangeSet, error) {
	if cs, ok := s.records[target]; ok {
		return cs, nil
	}
	return nil, store.ErrNotFound
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

func setupTestServer(t *testing.T) (*Server, *store.SQLiteStore, *namespace.Manager, store.Symbol) {
	t.Helper()
	ctx := context.Background()
	tmpDir := t.TempDir()

	st, err := store.OpenSQLite(ctx, filepath.Join(tmpDir, "graph.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	src := []byte("package demo\n\nfunc Helper() int { return 1 }\n\nfunc Compute(x int) int {\n\treturn Helper() + x\n}\n")
	syms, err := graph.IndexFile(ctx, st, "demo.go", src)
	if err != nil {
		t.Fatalf("IndexFile: %v", err)
	}
	var computeSym store.Symbol
	for _, s := range syms {
		if s.Name == "Compute" {
			computeSym = s
			break
		}
	}
	if computeSym.ID == "" {
		t.Fatalf("expected Compute symbol to be indexed")
	}

	mgr, err := namespace.OpenManager(ctx, filepath.Join(tmpDir, "namespaces.db"), st)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	hist := &stubHistoryProvider{
		records: map[string][]store.ChangeSet{
			computeSym.ID: {
				{
					ID:                "cs-1",
					Intent:            "Add Compute function",
					SemanticDiff:      "+func Compute(x int) int",
					VerificationProof: "go test ./...",
					CreatedAt:         "2026-12-30T00:00:00Z",
				},
			},
		},
	}

	srv := NewServer(st, mgr, hist)
	return srv, st, mgr, computeSym
}

func callRPC(t *testing.T, srv *Server, req rpcRequest) rpcResponse {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	respBytes, hasResp := srv.HandleJSON(context.Background(), raw)
	if !hasResp {
		t.Fatalf("expected response for request %s", req.Method)
	}
	var resp rpcResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("unmarshal response %q: %v", string(respBytes), err)
	}
	return resp
}

func TestServerInitializeAndToolsList(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)

	initResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]any{
			"protocolVersion": ProtocolVersion,
			"clientInfo":      map[string]any{"name": "test-client", "version": "1.0.0"},
		},
	})
	if initResp.Error != nil {
		t.Fatalf("initialize error: %+v", initResp.Error)
	}
	var initResult struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(initResp.Result, &initResult); err != nil {
		t.Fatalf("unmarshal init result: %v", err)
	}
	if initResult.ProtocolVersion != ProtocolVersion {
		t.Fatalf("protocolVersion = %q, want %q", initResult.ProtocolVersion, ProtocolVersion)
	}
	if initResult.ServerInfo.Name != "svcs" {
		t.Fatalf("serverInfo.name = %q, want svcs", initResult.ServerInfo.Name)
	}

	listResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	})
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}
	var listResult struct {
		Tools []ToolDefinition `json:"tools"`
	}
	if err := json.Unmarshal(listResp.Result, &listResult); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}

	validToolNameRe := regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	wantTools := map[string]bool{
		"graph_query":      false,
		"namespace_fork":   false,
		"symbol_patch":     false,
		"merge_simulate":   false,
		"history_why":      false,
		"namespace_verify": false,
		"namespace_commit": false,
	}
	for _, tool := range listResult.Tools {
		if !validToolNameRe.MatchString(tool.Name) {
			t.Fatalf("tool name %q violates ^[a-zA-Z0-9_-]{1,64}$", tool.Name)
		}
		if !validToolNameRe.MatchString("mcp_svcs_" + tool.Name) {
			t.Fatalf("prefixed tool name %q violates ^[a-zA-Z0-9_-]{1,64}$", "mcp_svcs_"+tool.Name)
		}
		if _, ok := wantTools[tool.Name]; ok {
			wantTools[tool.Name] = true
		}
	}
	for name, seen := range wantTools {
		if !seen {
			t.Fatalf("missing tool %q in tools/list", name)
		}
	}
}

func TestServerToolCallsUnderscoreNames(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)

	qResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      301,
		Method:  "tools/call",
		Params: map[string]any{
			"name": "graph_query",
			"arguments": map[string]any{
				"symbol": "Compute",
				"depth":  1,
			},
		},
	})
	if qResp.Error != nil {
		t.Fatalf("graph_query error: %+v", qResp.Error)
	}
	var qTool CallToolResult
	if err := json.Unmarshal(qResp.Result, &qTool); err != nil {
		t.Fatalf("unmarshal graph_query result: %v", err)
	}
	if qTool.IsError || len(qTool.Content) == 0 || !strings.Contains(qTool.Content[0].Text, "Helper") {
		t.Fatalf("unexpected graph_query output: %+v", qTool)
	}

	fResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      302,
		Method:  "tools/call",
		Params: map[string]any{
			"name": "namespace_fork",
			"arguments": map[string]any{
				"intent_id":         "underscore-intent",
				"base_changeset_id": "cs-1",
			},
		},
	})
	if fResp.Error != nil {
		t.Fatalf("namespace_fork error: %+v", fResp.Error)
	}
}

func TestServerToolCallsEndToEnd(t *testing.T) {
	srv, _, _, computeSym := setupTestServer(t)

	// 1. graph.query
	qResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      10,
		Method:  "tools/call",
		Params: map[string]any{
			"name": "graph.query",
			"arguments": map[string]any{
				"symbol": "Compute",
				"depth":  1,
			},
		},
	})
	if qResp.Error != nil {
		t.Fatalf("graph.query error: %+v", qResp.Error)
	}
	var qTool CallToolResult
	if err := json.Unmarshal(qResp.Result, &qTool); err != nil {
		t.Fatalf("unmarshal graph.query result: %v", err)
	}
	if qTool.IsError || len(qTool.Content) == 0 || !strings.Contains(qTool.Content[0].Text, "Helper") {
		t.Fatalf("unexpected graph.query output: %+v", qTool)
	}

	// 2. namespace.fork (two namespaces)
	for i, intent := range []string{"intent-a", "intent-b"} {
		fResp := callRPC(t, srv, rpcRequest{
			JSONRPC: "2.0",
			ID:      20 + i,
			Method:  "tools/call",
			Params: map[string]any{
				"name": "namespace.fork",
				"arguments": map[string]any{
					"intent_id":         intent,
					"base_changeset_id": "cs-1",
				},
			},
		})
		if fResp.Error != nil {
			t.Fatalf("namespace.fork(%s) error: %+v", intent, fResp.Error)
		}
	}

	// 3. symbol.patch in intent-a
	pResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      30,
		Method:  "tools/call",
		Params: map[string]any{
			"name": "symbol.patch",
			"arguments": map[string]any{
				"intent_id": "intent-a",
				"symbol_id": computeSym.ID,
				"new_code":  "func Compute(x int) int {\n\treturn Helper() + x + 1\n}",
			},
		},
	})
	if pResp.Error != nil {
		t.Fatalf("symbol.patch error: %+v", pResp.Error)
	}
	var pTool CallToolResult
	if err := json.Unmarshal(pResp.Result, &pTool); err != nil {
		t.Fatalf("unmarshal symbol.patch result: %v", err)
	}
	if pTool.IsError || len(pTool.Content) == 0 || !strings.Contains(pTool.Content[0].Text, computeSym.ID) {
		t.Fatalf("unexpected symbol.patch output: %+v", pTool)
	}

	// 4. merge.simulate (intent-a vs intent-b, clean merge)
	mResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      40,
		Method:  "tools/call",
		Params: map[string]any{
			"name": "merge.simulate",
			"arguments": map[string]any{
				"ns_a": "intent-a",
				"ns_b": "intent-b",
			},
		},
	})
	if mResp.Error != nil {
		t.Fatalf("merge.simulate error: %+v", mResp.Error)
	}
	var mTool CallToolResult
	if err := json.Unmarshal(mResp.Result, &mTool); err != nil {
		t.Fatalf("unmarshal merge.simulate result: %v", err)
	}
	if mTool.IsError || len(mTool.Content) == 0 || !strings.Contains(mTool.Content[0].Text, `"Conflict":false`) {
		t.Fatalf("unexpected merge.simulate output: %+v", mTool)
	}

	// 5. history.why
	hResp := callRPC(t, srv, rpcRequest{
		JSONRPC: "2.0",
		ID:      50,
		Method:  "tools/call",
		Params: map[string]any{
			"name": "history.why",
			"arguments": map[string]any{
				"target": computeSym.ID,
			},
		},
	})
	if hResp.Error != nil {
		t.Fatalf("history.why error: %+v", hResp.Error)
	}
	var hTool CallToolResult
	if err := json.Unmarshal(hResp.Result, &hTool); err != nil {
		t.Fatalf("unmarshal history.why result: %v", err)
	}
	if hTool.IsError || len(hTool.Content) == 0 || !strings.Contains(hTool.Content[0].Text, "Add Compute function") {
		t.Fatalf("unexpected history.why output: %+v", hTool)
	}
}

func TestServerErrorCodesAndStdio(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)

	tests := []struct {
		name     string
		req      rpcRequest
		wantCode int
	}{
		{
			name: "unknown jsonrpc method",
			req: rpcRequest{
				JSONRPC: "2.0",
				ID:      101,
				Method:  "unknown/method",
			},
			wantCode: ErrCodeMethodNotFound,
		},
		{
			name: "unknown tool name",
			req: rpcRequest{
				JSONRPC: "2.0",
				ID:      102,
				Method:  "tools/call",
				Params: map[string]any{
					"name":      "nonexistent.tool",
					"arguments": map[string]any{},
				},
			},
			wantCode: ErrCodeMethodNotFound,
		},
		{
			name: "missing required symbol_id in symbol.patch",
			req: rpcRequest{
				JSONRPC: "2.0",
				ID:      103,
				Method:  "tools/call",
				Params: map[string]any{
					"name": "symbol.patch",
					"arguments": map[string]any{
						"intent_id": "intent-a",
						"new_code":  "func X() {}",
					},
				},
			},
			wantCode: ErrCodeInvalidParams,
		},
		{
			name: "missing symbol in graph.query",
			req: rpcRequest{
				JSONRPC: "2.0",
				ID:      104,
				Method:  "tools/call",
				Params: map[string]any{
					"name":      "graph.query",
					"arguments": map[string]any{},
				},
			},
			wantCode: ErrCodeInvalidParams,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := callRPC(t, srv, tc.req)
			if resp.Error == nil {
				t.Fatalf("expected error code %d, got nil", tc.wantCode)
			}
			if resp.Error.Code != tc.wantCode {
				t.Fatalf("error code = %d, want %d (msg=%q)", resp.Error.Code, tc.wantCode, resp.Error.Message)
			}
		})
	}

	// Verify stdio transport handles newline-delimited JSON-RPC and ignores notifications.
	in := strings.NewReader(
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
			`{"jsonrpc":"2.0","id":200,"method":"ping"}` + "\n",
	)
	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), in, &out); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 stdio response line, got %d: %q", len(lines), out.String())
	}
	var pingResp rpcResponse
	if err := json.Unmarshal([]byte(lines[0]), &pingResp); err != nil {
		t.Fatalf("unmarshal stdio ping response: %v", err)
	}
	if pingResp.Error != nil {
		t.Fatalf("unexpected ping error: %+v", pingResp.Error)
	}
}
