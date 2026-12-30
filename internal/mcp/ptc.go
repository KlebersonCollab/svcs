package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
)

const (
	defaultPTCTimeoutSeconds = 10
	maxPTCTimeoutSeconds     = 60
	maxPTCToolCalls          = 100
)

// PTCResult captures the output of a sandboxed svcs_exec Programmatic Tool Calling script.
type PTCResult struct {
	Result    any      `json:"result"`
	Logs      []string `json:"logs"`
	ToolCalls int      `json:"tool_calls"`
}

var ptcBoundTools = []string{
	"graph_query",
	"graph_search",
	"impact_analyze",
	"history_why",
	"namespace_fork",
	"namespace_list",
	"namespace_discard",
	"namespace_rebase",
	"symbol_add",
	"symbol_patch",
	"symbol_delete",
	"symbol_revert",
	"merge_simulate",
	"merge_apply",
	"namespace_verify",
	"namespace_commit",
	"plugin_call",
}

func (s *Server) execPTC(ctx context.Context, code string, timeoutSec int) (PTCResult, error) {
	if strings.TrimSpace(code) == "" {
		return PTCResult{}, errors.New("code is required")
	}
	if timeoutSec <= 0 {
		timeoutSec = defaultPTCTimeoutSeconds
	}
	if timeoutSec > maxPTCTimeoutSeconds {
		timeoutSec = maxPTCTimeoutSeconds
	}

	vm := goja.New()
	var logs []string
	toolCalls := 0

	consoleObj := vm.NewObject()
	_ = consoleObj.Set("log", func(call goja.FunctionCall) goja.Value {
		parts := make([]string, len(call.Arguments))
		for i, a := range call.Arguments {
			parts[i] = a.String()
		}
		logs = append(logs, strings.Join(parts, " "))
		return goja.Undefined()
	})
	_ = vm.Set("console", consoleObj)

	svcsObj := vm.NewObject()
	for _, toolName := range ptcBoundTools {
		name := toolName
		_ = svcsObj.Set(name, func(call goja.FunctionCall) goja.Value {
			if ctx.Err() != nil {
				panic(vm.NewGoError(ctx.Err()))
			}
			toolCalls++
			if toolCalls > maxPTCToolCalls {
				panic(vm.NewGoError(fmt.Errorf("ptc tool call limit exceeded (%d)", maxPTCToolCalls)))
			}

			var rawArgs json.RawMessage = json.RawMessage("{}")
			if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) && !goja.IsNull(call.Arguments[0]) {
				exported := call.Arguments[0].Export()
				b, err := json.Marshal(exported)
				if err != nil {
					panic(vm.NewGoError(fmt.Errorf("marshal %s args: %w", name, err)))
				}
				rawArgs = b
			}

			res, rpcErr := s.callTool(ctx, name, rawArgs)
			if rpcErr != nil {
				panic(vm.NewGoError(fmt.Errorf("%s failed (%d): %s", name, rpcErr.Code, rpcErr.Message)))
			}
			if res.IsError {
				msg := "tool error"
				if len(res.Content) > 0 {
					msg = res.Content[0].Text
				}
				panic(vm.NewGoError(fmt.Errorf("%s error: %s", name, msg)))
			}
			if len(res.Content) == 0 {
				return goja.Null()
			}
			var decoded any
			if err := json.Unmarshal([]byte(res.Content[0].Text), &decoded); err == nil {
				return vm.ToValue(decoded)
			}
			return vm.ToValue(res.Content[0].Text)
		})
	}
	_ = svcsObj.Set("svcs_exec", func(call goja.FunctionCall) goja.Value {
		panic(vm.NewGoError(errors.New("recursive svcs_exec is forbidden")))
	})
	_ = vm.Set("svcs", svcsObj)

	timer := time.AfterFunc(time.Duration(timeoutSec)*time.Second, func() {
		vm.Interrupt("svcs_exec execution timeout")
	})
	defer timer.Stop()

	wrapped := "(function() {\n" + code + "\n})()"
	val, err := vm.RunString(wrapped)
	if err != nil {
		return PTCResult{Logs: logs, ToolCalls: toolCalls}, fmt.Errorf("ptc execution failed: %w", err)
	}

	if logs == nil {
		logs = []string{}
	}
	var exported any
	if val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) {
		exported = val.Export()
	}
	return PTCResult{
		Result:    exported,
		Logs:      logs,
		ToolCalls: toolCalls,
	}, nil
}
