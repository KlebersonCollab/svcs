package mcp_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/mcp"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func TestGraphHistoryProviderAndFallback(t *testing.T) {
	ctx := context.Background()
	srv, st, mgr, repoDir, calcTax := setupVerifyCommitServer(t)

	// Commit two ChangeSets affecting CalculateTax.
	if _, err := mgr.Fork(ctx, "ns-h1", ""); err != nil {
		t.Fatalf("Fork ns-h1: %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-h1", calcTax.ID, "func CalculateTax(v float64) float64 {\n\treturn v * 0.2\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-h1: %v", err)
	}
	cs1, err := graph.CommitChangeSet(ctx, mgr, "ns-h1", graph.ChangeSetOptions{
		Intent:            "feat: set tax rate to 20%",
		VerificationProof: `{"exit_code":0,"output_sha256":"p1"}`,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs1: %v", err)
	}

	if _, err := mgr.Fork(ctx, "ns-h2", cs1.ID); err != nil {
		t.Fatalf("Fork ns-h2: %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-h2", calcTax.ID, "func CalculateTax(v float64) float64 {\n\treturn v * 0.25\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-h2: %v", err)
	}
	cs2, err := graph.CommitChangeSet(ctx, mgr, "ns-h2", graph.ChangeSetOptions{
		ParentID:          cs1.ID,
		Intent:            "feat: bump tax rate to 25%",
		VerificationProof: `{"exit_code":0,"output_sha256":"p2"}`,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs2: %v", err)
	}

	// Direct GraphHistoryProvider checks: ChangeSet ID, Symbol ID, Symbol Name, and unknown target.
	provider := mcp.NewGraphHistoryProvider(st, filepath.Join(repoDir, ".svcs", "svcs.db"))

	byCS, err := provider.Why(ctx, cs1.ID)
	if err != nil {
		t.Fatalf("Why(cs1.ID) error = %v", err)
	}
	if len(byCS) != 1 || byCS[0].ID != cs1.ID {
		t.Fatalf("unexpected Why(cs1.ID) result: %+v", byCS)
	}

	bySymID, err := provider.Why(ctx, calcTax.ID)
	if err != nil {
		t.Fatalf("Why(calcTax.ID) error = %v", err)
	}
	if len(bySymID) != 2 || bySymID[0].ID != cs2.ID || bySymID[1].ID != cs1.ID {
		t.Fatalf("unexpected Why(calcTax.ID) result: %+v", bySymID)
	}

	bySymName, err := provider.Why(ctx, "CalculateTax")
	if err != nil {
		t.Fatalf("Why(CalculateTax) error = %v", err)
	}
	if len(bySymName) != 2 || bySymName[0].ID != cs2.ID || bySymName[1].ID != cs1.ID {
		t.Fatalf("unexpected Why(CalculateTax) result: %+v", bySymName)
	}

	unknown, err := provider.Why(ctx, "NoSuchSymbolOrCS")
	if err != nil {
		t.Fatalf("Why(unknown) error = %v", err)
	}
	if len(unknown) != 0 {
		t.Fatalf("expected empty history for unknown target, got %+v", unknown)
	}

	// Verify Server with hist == nil falls back to GraphHistoryProvider for symbol name.
	req := `{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"history_why","arguments":{"target":"CalculateTax"}}}`
	raw := srv.HandleRaw(ctx, []byte(req))
	var resp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("unmarshal history_why: %v", err)
	}
	if resp.Error != nil || resp.Result.IsError {
		t.Fatalf("history_why failed: err=%+v res=%+v", resp.Error, resp.Result)
	}
	var got []store.ChangeSet
	if err := json.Unmarshal([]byte(resp.Result.Content[0].Text), &got); err != nil {
		t.Fatalf("unmarshal history_why payload: %v", err)
	}
	if len(got) != 2 || got[0].ID != cs2.ID {
		t.Fatalf("expected 2 changesets via history_why fallback, got %+v", got)
	}
}

func TestMCPNamespaceListDiscardAndAutoCloseOnCommit(t *testing.T) {
	ctx := context.Background()
	srv, _, mgr, _, calcTax := setupVerifyCommitServer(t)

	// 1. Empty namespace_list returns [].
	listReq := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"namespace.list","arguments":{}}}`
	var listResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(srv.HandleRaw(ctx, []byte(listReq)), &listResp); err != nil {
		t.Fatalf("unmarshal namespace.list: %v", err)
	}
	if listResp.Error != nil || listResp.Result.IsError {
		t.Fatalf("namespace.list failed: err=%+v res=%+v", listResp.Error, listResp.Result)
	}
	var listed []namespace.Namespace
	if err := json.Unmarshal([]byte(listResp.Result.Content[0].Text), &listed); err != nil {
		t.Fatalf("unmarshal listed namespaces: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("expected 0 namespaces initially, got %d", len(listed))
	}

	// 2. Fork two namespaces and verify namespace_list returns both.
	if _, err := mgr.Fork(ctx, "ns-keep", "cs_0"); err != nil {
		t.Fatalf("Fork ns-keep: %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-drop", "cs_0"); err != nil {
		t.Fatalf("Fork ns-drop: %v", err)
	}

	listResp = struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}{}
	if err := json.Unmarshal(srv.HandleRaw(ctx, []byte(listReq)), &listResp); err != nil {
		t.Fatalf("unmarshal namespace.list: %v", err)
	}
	if err := json.Unmarshal([]byte(listResp.Result.Content[0].Text), &listed); err != nil {
		t.Fatalf("unmarshal listed namespaces: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("expected 2 namespaces, got %d", len(listed))
	}

	// 3. namespace_discard removes ns-drop.
	discardReq := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"namespace.discard","arguments":{"intent_id":"ns-drop"}}}`
	var discardResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(srv.HandleRaw(ctx, []byte(discardReq)), &discardResp); err != nil {
		t.Fatalf("unmarshal namespace.discard: %v", err)
	}
	if discardResp.Error != nil || discardResp.Result.IsError {
		t.Fatalf("namespace.discard failed: err=%+v res=%+v", discardResp.Error, discardResp.Result)
	}

	// Missing intent_id -> -32602.
	badDiscard := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"namespace_discard","arguments":{}}}`
	var badResp struct {
		Error *mcp.RPCError `json:"error"`
	}
	_ = json.Unmarshal(srv.HandleRaw(ctx, []byte(badDiscard)), &badResp)
	if badResp.Error == nil || badResp.Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected -32602 for missing intent_id, got %+v", badResp.Error)
	}

	// Unknown intent_id -> IsError=true.
	missingDiscard := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"namespace_discard","arguments":{"intent_id":"ns-does-not-exist"}}}`
	var missingResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	_ = json.Unmarshal(srv.HandleRaw(ctx, []byte(missingDiscard)), &missingResp)
	if missingResp.Error != nil || !missingResp.Result.IsError {
		t.Fatalf("expected IsError=true for missing namespace, got err=%+v res=%+v", missingResp.Error, missingResp.Result)
	}

	// 4. Commit ns-keep and verify it is auto-discarded from namespace_list.
	if _, err := mgr.PatchSymbol(ctx, "ns-keep", calcTax.ID, "func CalculateTax(v float64) float64 {\n\treturn v * 0.3\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-keep: %v", err)
	}
	commitReq := `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"namespace_commit","arguments":{"intent_id":"ns-keep","intent":"Raise tax to 30%","verification_proof":"{\"exit_code\":0}","allow_unverified":true}}}`
	var commitResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(srv.HandleRaw(ctx, []byte(commitReq)), &commitResp); err != nil {
		t.Fatalf("unmarshal namespace_commit: %v", err)
	}
	if commitResp.Error != nil || commitResp.Result.IsError {
		t.Fatalf("namespace_commit failed: err=%+v res=%+v", commitResp.Error, commitResp.Result)
	}

	listResp = struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}{}
	if err := json.Unmarshal(srv.HandleRaw(ctx, []byte(listReq)), &listResp); err != nil {
		t.Fatalf("unmarshal namespace.list after commit: %v", err)
	}
	if err := json.Unmarshal([]byte(listResp.Result.Content[0].Text), &listed); err != nil {
		t.Fatalf("unmarshal listed namespaces after commit: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("expected 0 namespaces after commit auto-discard, got %+v", listed)
	}
}

func TestMCPSymbolDeleteTool(t *testing.T) {
	ctx := context.Background()
	srv, _, mgr, _, calcTax := setupVerifyCommitServer(t)

	if _, err := mgr.Fork(ctx, "ns-del-mcp", "cs-0"); err != nil {
		t.Fatalf("Fork: %v", err)
	}

	delReq := `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"symbol_delete","arguments":{"intent_id":"ns-del-mcp","symbol_id":"` + calcTax.ID + `"}}}`
	var delResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(srv.HandleRaw(ctx, []byte(delReq)), &delResp); err != nil {
		t.Fatalf("unmarshal symbol_delete: %v", err)
	}
	if delResp.Error != nil || delResp.Result.IsError {
		t.Fatalf("symbol_delete failed: err=%+v res=%+v", delResp.Error, delResp.Result)
	}

	delIDs, err := mgr.ListDeletedSymbolIDs(ctx, "ns-del-mcp")
	if err != nil || len(delIDs) != 1 || delIDs[0] != calcTax.ID {
		t.Fatalf("expected tombstoned %s, got %+v (err=%v)", calcTax.ID, delIDs, err)
	}
}
