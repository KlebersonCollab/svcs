package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kleber/svcs/internal/mcp"
)

func TestMCPSvcsExec_ProgrammaticToolCallingAndGuards(t *testing.T) {
	ctx := context.Background()
	srv, _, _, _, _ := setupVerifyCommitServer(t)

	// 1. Multi-step PTC script calls svcs.graph_search + svcs.graph_query and returns filtered summary.
	script := `
		var found = svcs.graph_search({query: "CalculateTax", scope: "symbols"});
		var names = [];
		for (var i = 0; i < found.symbols.length; i++) {
			var q = svcs.graph_query({symbol: found.symbols[i].id, depth: 1, view: "skeleton"});
			for (var j = 0; j < q.Symbols.length; j++) {
				names.push(q.Symbols[j].Name);
			}
		}
		console.log("count=" + names.length);
		return { matched: found.symbols.length, names: names };
	`
	execArgs, _ := json.Marshal(map[string]any{
		"code":            script,
		"timeout_seconds": 5,
	})
	raw := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":100,"method":"tools/call","params":{"name":"svcs_exec","arguments":`+string(execArgs)+`}}`))
	var resp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("unmarshal svcs_exec: %v", err)
	}
	if resp.Error != nil || resp.Result.IsError {
		t.Fatalf("svcs_exec failed: err=%+v res=%+v", resp.Error, resp.Result)
	}

	var out struct {
		Result struct {
			Matched int      `json:"matched"`
			Names   []string `json:"names"`
		} `json:"result"`
		Logs      []string `json:"logs"`
		ToolCalls int      `json:"tool_calls"`
	}
	if err := json.Unmarshal([]byte(resp.Result.Content[0].Text), &out); err != nil {
		t.Fatalf("unmarshal svcs_exec payload: %v", err)
	}
	if out.Result.Matched == 0 || len(out.Result.Names) == 0 || out.ToolCalls < 2 || len(out.Logs) == 0 {
		t.Fatalf("unexpected svcs_exec output: %+v", out)
	}

	// 2. Infinite loop is interrupted by timeout_seconds.
	loopArgs, _ := json.Marshal(map[string]any{
		"code":            "while (true) {}",
		"timeout_seconds": 1,
	})
	rawLoop := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":101,"method":"tools/call","params":{"name":"svcs_exec","arguments":`+string(loopArgs)+`}}`))
	var loopResp struct {
		Result mcp.CallToolResult `json:"result"`
	}
	_ = json.Unmarshal(rawLoop, &loopResp)
	if !loopResp.Result.IsError {
		t.Fatalf("expected IsError=true on infinite loop timeout")
	}

	// 3. Empty code returns -32602.
	rawEmpty := srv.HandleRaw(ctx, []byte(`{"jsonrpc":"2.0","id":102,"method":"tools/call","params":{"name":"svcs_exec","arguments":{"code":""}}}`))
	var emptyResp struct {
		Error *mcp.RPCError `json:"error"`
	}
	_ = json.Unmarshal(rawEmpty, &emptyResp)
	if emptyResp.Error == nil || emptyResp.Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected -32602 for empty code, got %+v", emptyResp.Error)
	}
}
