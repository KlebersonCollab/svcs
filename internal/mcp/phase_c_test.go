package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kleber/svcs/internal/mcp"
)

func TestMCPPhaseC_MergeApplyRebaseRevertAndLeases(t *testing.T) {
	ctx := context.Background()
	srv, _, mgr, _, calcTax := setupVerifyCommitServer(t)

	if _, err := mgr.Fork(ctx, "ns-lease-1", ""); err != nil {
		t.Fatalf("Fork ns-lease-1 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-lease-1", calcTax.ID, "func CalculateTax(v float64) float64 {\n\treturn v * 0.15\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-lease-1 error = %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-lease-2", ""); err != nil {
		t.Fatalf("Fork ns-lease-2 error = %v", err)
	}

	// 1. Patching same symbol in ns-lease-2 surfaces advisory warning.
	patchArgs, _ := json.Marshal(map[string]any{
		"intent_id": "ns-lease-2",
		"symbol_id": calcTax.ID,
		"new_code":  "func CalculateTax(v float64) float64 {\n\treturn v * 0.25\n}",
	})
	rawPatch := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":200,"method":"tools/call","params":{"name":"symbol_patch","arguments":`+string(patchArgs)+`}}`))
	var patchResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(rawPatch, &patchResp); err != nil {
		t.Fatalf("unmarshal symbol_patch: %v", err)
	}
	if patchResp.Error != nil || patchResp.Result.IsError {
		t.Fatalf("symbol_patch failed: %+v", patchResp)
	}
	var patchPayload struct {
		AdvisoryWarnings []string `json:"advisory_warnings"`
	}
	if err := json.Unmarshal([]byte(patchResp.Result.Content[0].Text), &patchPayload); err != nil {
		t.Fatalf("unmarshal patch payload: %v", err)
	}
	if len(patchPayload.AdvisoryWarnings) == 0 {
		t.Fatalf("expected advisory_warnings when patching symbol held by ns-lease-1")
	}

	// 2. namespace_list surfaces touched_symbols and overlaps.
	rawList := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":201,"method":"tools/call","params":{"name":"namespace_list","arguments":{}}}`))
	var listResp struct {
		Result mcp.CallToolResult `json:"result"`
	}
	_ = json.Unmarshal(rawList, &listResp)
	var listed []struct {
		IntentID       string   `json:"IntentID"`
		TouchedSymbols []string `json:"touched_symbols"`
		Overlaps       []any    `json:"overlaps"`
	}
	if err := json.Unmarshal([]byte(listResp.Result.Content[0].Text), &listed); err != nil {
		t.Fatalf("unmarshal namespace_list: %v", err)
	}
	if len(listed) != 2 || len(listed[0].TouchedSymbols) == 0 || len(listed[0].Overlaps) == 0 {
		t.Fatalf("expected touched_symbols and overlaps in namespace_list, got %+v", listed)
	}

	// 3. symbol_revert clears uncommitted overlay edit when changeset_id is omitted.
	revArgs, _ := json.Marshal(map[string]any{
		"intent_id": "ns-lease-2",
		"symbol_id": calcTax.ID,
	})
	rawRev := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":202,"method":"tools/call","params":{"name":"symbol_revert","arguments":`+string(revArgs)+`}}`))
	var revResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(rawRev, &revResp); err != nil {
		t.Fatalf("unmarshal symbol_revert: %v", err)
	}
	if revResp.Error != nil || revResp.Result.IsError {
		t.Fatalf("symbol_revert failed: err=%+v res=%+v", revResp.Error, revResp.Result)
	}
}
