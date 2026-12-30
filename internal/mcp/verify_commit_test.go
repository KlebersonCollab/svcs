package mcp_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/mcp"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/sandbox"
	"github.com/kleber/svcs/internal/store"
)

func setupVerifyCommitServer(t *testing.T) (*mcp.Server, store.Store, *namespace.Manager, string, store.Symbol) {
	t.Helper()
	ctx := context.Background()
	repoDir := t.TempDir()

	if err := os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte("module example.com/billing\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	billingSrc := `package billing

func CalculateTax(v float64) float64 {
	return v * 0.1
}
`
	testSrc := `package billing

import "testing"

func TestCalculateTax(t *testing.T) {
	if CalculateTax(100) != 20 {
		t.Fatalf("expected 20, got %v", CalculateTax(100))
	}
}
`
	if err := os.WriteFile(filepath.Join(repoDir, "billing.go"), []byte(billingSrc), 0o644); err != nil {
		t.Fatalf("write billing.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "billing_test.go"), []byte(testSrc), 0o644); err != nil {
		t.Fatalf("write billing_test.go: %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(repoDir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	syms, err := graph.IndexFile(ctx, st, "billing.go", []byte(billingSrc))
	if err != nil || len(syms) == 0 {
		t.Fatalf("IndexFile(billing.go) = %v, len=%d", err, len(syms))
	}
	if _, err := graph.IndexFile(ctx, st, "billing_test.go", []byte(testSrc)); err != nil {
		t.Fatalf("IndexFile(billing_test.go) = %v", err)
	}

	mgr, err := namespace.OpenManager(ctx, filepath.Join(repoDir, ".svcs", "namespaces.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	srv := mcp.NewServerWithOptions(st, mgr, nil, mcp.ServerOptions{RepoDir: repoDir})
	return srv, st, mgr, repoDir, syms[0]
}

func TestMCPVerifyAndCommitLifecycle(t *testing.T) {
	ctx := context.Background()
	srv, st, mgr, _, calcTax := setupVerifyCommitServer(t)

	if _, err := mgr.Fork(ctx, "intent-mcp", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-mcp", calcTax.ID, "func CalculateTax(v float64) float64 {\n\treturn v * 0.2\n}"); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	// 1. namespace.verify executes scoped tests in Ephemeral Workspace.
	verifyReq := `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"namespace.verify","arguments":{"intent_id":"intent-mcp","timeout_seconds":30}}}`
	rawVerify := srv.HandleRaw(ctx, []byte(verifyReq))
	var verifyResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(rawVerify, &verifyResp); err != nil {
		t.Fatalf("unmarshal verify: %v", err)
	}
	if verifyResp.Error != nil || verifyResp.Result.IsError {
		t.Fatalf("namespace.verify failed: err=%+v, res=%+v", verifyResp.Error, verifyResp.Result)
	}

	var proof sandbox.VerificationProof
	if err := json.Unmarshal([]byte(verifyResp.Result.Content[0].Text), &proof); err != nil {
		t.Fatalf("unmarshal proof: %v", err)
	}
	if proof.ExitCode != 0 || len(proof.OutputSHA256) != 64 {
		t.Fatalf("unexpected proof: %+v", proof)
	}

	// 2. namespace.commit persists ChangeSet and updates main graph.
	proofJSON, _ := json.Marshal(proof)
	commitArgs, _ := json.Marshal(map[string]any{
		"intent_id":          "intent-mcp",
		"intent":             "Increase tax rate to 20%",
		"verification_proof": string(proofJSON),
	})
	commitReq := `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"namespace.commit","arguments":` + string(commitArgs) + `}}`
	rawCommit := srv.HandleRaw(ctx, []byte(commitReq))
	var commitResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(rawCommit, &commitResp); err != nil {
		t.Fatalf("unmarshal commit: %v", err)
	}
	if commitResp.Error != nil || commitResp.Result.IsError {
		t.Fatalf("namespace.commit failed: err=%+v, res=%+v", commitResp.Error, commitResp.Result)
	}

	updated, err := st.GetSymbol(ctx, calcTax.ID)
	if err != nil || !strings.Contains(updated.Body, "0.2") {
		t.Fatalf("expected main store symbol updated to 0.2, got %+v (err=%v)", updated, err)
	}
}

func TestMCPVerifyAndCommitValidationAndFailure(t *testing.T) {
	ctx := context.Background()
	srv, _, mgr, _, calcTax := setupVerifyCommitServer(t)

	// AC-2: Missing intent_id -> -32602.
	raw := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"namespace.verify","arguments":{}}}`))
	var resp struct {
		Error *mcp.RPCError `json:"error"`
	}
	_ = json.Unmarshal(raw, &resp)
	if resp.Error == nil || resp.Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected -32602 for missing intent_id, got %+v", resp.Error)
	}

	// AC-2: Missing intent -> -32602.
	raw = srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"namespace.commit","arguments":{"intent_id":"x"}}}`))
	resp.Error = nil
	_ = json.Unmarshal(raw, &resp)
	if resp.Error == nil || resp.Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected -32602 for missing intent, got %+v", resp.Error)
	}

	// AC-3: Failing proof blocks namespace.commit.
	if _, err := mgr.Fork(ctx, "intent-bad-proof", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-bad-proof", calcTax.ID, "func CalculateTax(v float64) float64 {\n\treturn v * 0.9\n}"); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}
	raw = srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"namespace.commit","arguments":{"intent_id":"intent-bad-proof","intent":"Bad commit","verification_proof":"{\"exit_code\":1}"}}}`))
	var toolResp struct {
		Result mcp.CallToolResult `json:"result"`
	}
	_ = json.Unmarshal(raw, &toolResp)
	if !toolResp.Result.IsError {
		t.Fatalf("expected IsError=true for failing verification proof")
	}
}

func TestMCPSymbolAddVerifyAndStrictOverlayHash(t *testing.T) {
	ctx := context.Background()
	srv, st, _, _, _ := setupVerifyCommitServer(t)

	// 1. Fork namespace and call symbol_add to add a new Go helper.
	rawFork := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":20,"method":"tools/call","params":{"name":"namespace_fork","arguments":{"intent_id":"intent-add"}}}`))
	var forkResp struct {
		Error *mcp.RPCError `json:"error"`
	}
	_ = json.Unmarshal(rawFork, &forkResp)
	if forkResp.Error != nil {
		t.Fatalf("namespace_fork error = %+v", forkResp.Error)
	}

	addArgs, _ := json.Marshal(map[string]any{
		"intent_id": "intent-add",
		"file_path": "discount.go",
		"code":      "func CalculateDiscount(v float64) float64 {\n\treturn v * 0.05\n}",
	})
	rawAdd := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"symbol_add","arguments":`+string(addArgs)+`}}`))
	var addResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(rawAdd, &addResp); err != nil {
		t.Fatalf("unmarshal symbol_add: %v", err)
	}
	if addResp.Error != nil || addResp.Result.IsError {
		t.Fatalf("symbol_add failed: err=%+v res=%+v", addResp.Error, addResp.Result)
	}

	// 2. Reject unbound manual proof without overlay_hash.
	rawBadCommit := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":22,"method":"tools/call","params":{"name":"namespace_commit","arguments":{"intent_id":"intent-add","intent":"Unbound proof","verification_proof":"{\"exit_code\":0}"}}}`))
	var badCommitResp struct {
		Result mcp.CallToolResult `json:"result"`
	}
	_ = json.Unmarshal(rawBadCommit, &badCommitResp)
	if !badCommitResp.Result.IsError {
		t.Fatalf("expected namespace_commit to reject unbound proof without overlay_hash")
	}

	// 3. Verify namespace, obtain overlay_hash-bound proof, and commit.
	rawVerify := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":23,"method":"tools/call","params":{"name":"namespace_verify","arguments":{"intent_id":"intent-add"}}}`))
	var verifyResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	_ = json.Unmarshal(rawVerify, &verifyResp)
	if verifyResp.Error != nil || verifyResp.Result.IsError {
		t.Fatalf("namespace_verify failed: err=%+v res=%+v", verifyResp.Error, verifyResp.Result)
	}

	var proof sandbox.VerificationProof
	if err := json.Unmarshal([]byte(verifyResp.Result.Content[0].Text), &proof); err != nil {
		t.Fatalf("unmarshal proof: %v", err)
	}
	if proof.OverlayHash == "" {
		t.Fatalf("expected VerificationProof.OverlayHash to be populated, got %+v", proof)
	}

	proofJSON, _ := json.Marshal(proof)
	commitArgs, _ := json.Marshal(map[string]any{
		"intent_id":          "intent-add",
		"intent":             "Add CalculateDiscount helper",
		"verification_proof": string(proofJSON),
	})
	rawCommit := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":24,"method":"tools/call","params":{"name":"namespace_commit","arguments":`+string(commitArgs)+`}}`))
	var commitResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	_ = json.Unmarshal(rawCommit, &commitResp)
	if commitResp.Error != nil || commitResp.Result.IsError {
		t.Fatalf("namespace_commit failed: err=%+v res=%+v", commitResp.Error, commitResp.Result)
	}

	found, err := st.FindSymbolsByName(ctx, "CalculateDiscount")
	if err != nil || len(found) != 1 {
		t.Fatalf("expected CalculateDiscount in store, got len=%d err=%v", len(found), err)
	}
}
