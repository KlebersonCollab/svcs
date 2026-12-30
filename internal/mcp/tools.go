package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/merge"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/sandbox"
	"github.com/kleber/svcs/internal/store"
)

// HistoryProvider resolves causal history for a symbol or changeset ID.
type HistoryProvider interface {
	Why(ctx context.Context, target string) ([]store.ChangeSet, error)
}

// ToolDefinition describes an MCP tool and its JSON Schema input parameters.
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// ToolContent represents a single content block returned by tools/call.
type ToolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallToolResult is the MCP tools/call response payload.
type CallToolResult struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

func defaultTools() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "graph_query",
			Description: "Query the AST Graph subgraph surrounding a symbol name or ID with optional view, direction, edge filter, and token budget.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"symbol":     map[string]any{"type": "string", "description": "Symbol ID or name"},
					"depth":      map[string]any{"type": "integer", "description": "Traversal depth (0..10)", "default": 1},
					"view":       map[string]any{"type": "string", "description": "Projection view: full, skeleton, or hybrid", "default": "full"},
					"direction":  map[string]any{"type": "string", "description": "Edge direction: both, incoming, or outgoing", "default": "both"},
					"edge_kinds": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional edge kind filter"},
					"max_tokens": map[string]any{"type": "integer", "description": "Optional approximate token budget", "default": 0},
				},
				"required": []string{"symbol"},
			},
		},
		{
			Name:        "graph_search",
			Description: "Full-text search (FTS5) over indexed symbols and ChangeSet intents.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Search query keywords"},
					"scope": map[string]any{"type": "string", "description": "Search scope: all, symbols, or changesets", "default": "all"},
					"limit": map[string]any{"type": "integer", "description": "Maximum results per category", "default": 20},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "impact_analyze",
			Description: "Analyze blast radius (direct/transitive callers, affected tests, competing open namespaces) for a symbol or Intent Namespace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"symbol":    map[string]any{"type": "string", "description": "Symbol ID or name"},
					"intent_id": map[string]any{"type": "string", "description": "Optional Intent Namespace ID"},
					"max_depth": map[string]any{"type": "integer", "description": "Max caller traversal depth", "default": 5},
				},
			},
		},
		{
			Name:        "svcs_exec",
			Description: "Programmatic Tool Calling (PTC) sandbox: execute a JavaScript snippet with svcs.* tool bindings in one round-trip.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code":            map[string]any{"type": "string", "description": "JavaScript body executed inside a function; use return to emit result"},
					"timeout_seconds": map[string]any{"type": "integer", "description": "Execution timeout in seconds (1..60)", "default": 10},
				},
				"required": []string{"code"},
			},
		},
		{
			Name:        "namespace_fork",
			Description: "Create an isolated Copy-on-Write Intent Namespace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id":         map[string]any{"type": "string"},
					"base_changeset_id": map[string]any{"type": "string"},
				},
				"required": []string{"intent_id"},
			},
		},
		{
			Name:        "symbol_add",
			Description: "Validate and add a new symbol into an Intent Namespace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id": map[string]any{"type": "string"},
					"file_path": map[string]any{"type": "string"},
					"code":      map[string]any{"type": "string"},
				},
				"required": []string{"intent_id", "file_path", "code"},
			},
		},
		{
			Name:        "symbol_patch",
			Description: "Validate and apply a semantic symbol patch inside an Intent Namespace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id": map[string]any{"type": "string"},
					"symbol_id": map[string]any{"type": "string"},
					"new_code":  map[string]any{"type": "string"},
				},
				"required": []string{"intent_id", "symbol_id", "new_code"},
			},
		},
		{
			Name:        "symbol_delete",
			Description: "Tombstone/delete a symbol inside an Intent Namespace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id": map[string]any{"type": "string"},
					"symbol_id": map[string]any{"type": "string"},
				},
				"required": []string{"intent_id", "symbol_id"},
			},
		},
		{
			Name:        "symbol_revert",
			Description: "Revert a single symbol inside an Intent Namespace to a prior ChangeSet snapshot (or clear uncommitted overlay changes if changeset_id is empty).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id":    map[string]any{"type": "string"},
					"symbol_id":    map[string]any{"type": "string"},
					"changeset_id": map[string]any{"type": "string", "description": "Optional ChangeSet ID to restore from"},
				},
				"required": []string{"intent_id", "symbol_id"},
			},
		},
		{
			Name:        "merge_simulate",
			Description: "Dry-run semantic merge between two Intent Namespaces using Optimistic Contract Locking.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ns_a": map[string]any{"type": "string"},
					"ns_b": map[string]any{"type": "string"},
				},
				"required": []string{"ns_a", "ns_b"},
			},
		},
		{
			Name:        "merge_apply",
			Description: "Simulate and materialize a conflict-free semantic merge of two Intent Namespaces into target_ns.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ns_a":      map[string]any{"type": "string"},
					"ns_b":      map[string]any{"type": "string"},
					"target_ns": map[string]any{"type": "string", "description": "Optional target namespace ID"},
				},
				"required": []string{"ns_a", "ns_b"},
			},
		},
		{
			Name:        "namespace_rebase",
			Description: "Rebase an Intent Namespace onto the latest base store, reporting any base-drift conflicts.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id":         map[string]any{"type": "string"},
					"base_changeset_id": map[string]any{"type": "string"},
				},
				"required": []string{"intent_id"},
			},
		},
		{
			Name:        "history_why",
			Description: "Retrieve causal ChangeSet intent and verification proofs for a symbol or changeset.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target": map[string]any{"type": "string", "description": "Symbol ID, symbol name, or ChangeSet ID"},
				},
				"required": []string{"target"},
			},
		},
		{
			Name:        "namespace_verify",
			Description: "Materialize an Ephemeral Workspace for an Intent Namespace, run affected subgraph tests, and return a VerificationProof.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id":       map[string]any{"type": "string"},
					"source_dir":      map[string]any{"type": "string"},
					"timeout_seconds": map[string]any{"type": "integer", "default": 30},
				},
				"required": []string{"intent_id"},
			},
		},
		{
			Name:        "namespace_list",
			Description: "List all active Copy-on-Write Intent Namespaces.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "namespace_discard",
			Description: "Discard an Intent Namespace and all of its uncommitted overlay changes.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id": map[string]any{"type": "string", "description": "Intent Namespace ID to discard"},
				},
				"required": []string{"intent_id"},
			},
		},
		{
			Name:        "namespace_commit",
			Description: "Build and commit a 3-block ChangeSet from an Intent Namespace into the main AST Graph.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent_id":          map[string]any{"type": "string"},
					"intent":             map[string]any{"type": "string"},
					"parent_id":          map[string]any{"type": "string"},
					"verification_proof": map[string]any{"type": "string"},
					"allow_unverified":   map[string]any{"type": "boolean", "default": false},
				},
				"required": []string{"intent_id", "intent"},
			},
		},
		{
			Name:        "plugin_call",
			Description: "Invoke a JSON-RPC method on a configured external SVCS plugin.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"plugin":          map[string]any{"type": "string", "description": "Configured plugin name"},
					"method":          map[string]any{"type": "string", "description": "JSON-RPC method name"},
					"params":          map[string]any{"description": "JSON-RPC method parameters"},
					"timeout_seconds": map[string]any{"type": "integer", "default": 10},
				},
				"required": []string{"plugin", "method"},
			},
		},
	}
}

func (s *Server) callTool(ctx context.Context, name string, rawArgs json.RawMessage) (CallToolResult, *RPCError) {
	switch strings.ReplaceAll(name, ".", "_") {
	case "graph_query":
		var args struct {
			Symbol    string   `json:"symbol"`
			Depth     *int     `json:"depth"`
			View      string   `json:"view"`
			Direction string   `json:"direction"`
			EdgeKinds []string `json:"edge_kinds"`
			MaxTokens int      `json:"max_tokens"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.Symbol == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: symbol"}
		}
		depth := 1
		if args.Depth != nil {
			depth = *args.Depth
		}
		var edgeKinds []store.EdgeKind
		for _, k := range args.EdgeKinds {
			edgeKinds = append(edgeKinds, store.EdgeKind(k))
		}
		sub, err := graph.QueryWithOptions(ctx, s.store, args.Symbol, graph.QueryOptions{
			Depth:     depth,
			View:      args.View,
			Direction: args.Direction,
			EdgeKinds: edgeKinds,
			MaxTokens: args.MaxTokens,
		})
		if err != nil {
			if errors.Is(err, graph.ErrInvalidDepth) || errors.Is(err, graph.ErrInvalidQueryOption) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			return toolErrorResult(err), nil
		}
		return toolJSONResult(sub)

	case "graph_search":
		var args struct {
			Query string `json:"query"`
			Scope string `json:"scope"`
			Limit int    `json:"limit"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if strings.TrimSpace(args.Query) == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: query"}
		}
		res, err := graph.Search(ctx, s.store, graph.SearchOptions{
			Query: args.Query,
			Scope: args.Scope,
			Limit: args.Limit,
		})
		if err != nil {
			if errors.Is(err, graph.ErrInvalidSearchOption) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res)

	case "impact_analyze":
		var args struct {
			Symbol   string `json:"symbol"`
			IntentID string `json:"intent_id"`
			MaxDepth int    `json:"max_depth"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.Symbol == "" && args.IntentID == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: symbol or intent_id"}
		}
		report, err := graph.AnalyzeImpact(ctx, s.store, s.namespaces, graph.ImpactOptions{
			Symbol:   args.Symbol,
			IntentID: args.IntentID,
			MaxDepth: args.MaxDepth,
		})
		if err != nil {
			if errors.Is(err, graph.ErrInvalidQueryOption) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			return toolErrorResult(err), nil
		}
		return toolJSONResult(report)

	case "svcs_exec":
		var args struct {
			Code           string `json:"code"`
			TimeoutSeconds int    `json:"timeout_seconds"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if strings.TrimSpace(args.Code) == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: code"}
		}
		res, err := s.execPTC(ctx, args.Code, args.TimeoutSeconds)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res)

	case "namespace_fork":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID        string `json:"intent_id"`
			BaseChangeSetID string `json:"base_changeset_id"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: intent_id"}
		}
		ns, err := s.namespaces.Fork(ctx, args.IntentID, args.BaseChangeSetID)
		if err != nil {
			if errors.Is(err, namespace.ErrInvalidIntentID) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			return toolErrorResult(err), nil
		}
		return toolJSONResult(ns)

	case "symbol_add":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID string `json:"intent_id"`
			FilePath string `json:"file_path"`
			Code     string `json:"code"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" || args.FilePath == "" || args.Code == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: intent_id, file_path, code"}
		}
		sym, err := s.namespaces.AddSymbol(ctx, args.IntentID, args.FilePath, args.Code)
		if err != nil {
			if errors.Is(err, namespace.ErrInvalidSymbolPatch) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			return toolErrorResult(err), nil
		}
		return toolJSONResult(sym)

	case "symbol_patch":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID string `json:"intent_id"`
			SymbolID string `json:"symbol_id"`
			NewCode  string `json:"new_code"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" || args.SymbolID == "" || args.NewCode == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: intent_id, symbol_id, new_code"}
		}
		sym, err := s.namespaces.PatchSymbol(ctx, args.IntentID, args.SymbolID, args.NewCode)
		if err != nil {
			if errors.Is(err, namespace.ErrInvalidSymbolPatch) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			return toolErrorResult(err), nil
		}
		competing, _ := s.namespaces.CompetingNamespacesForSymbol(ctx, args.IntentID, args.SymbolID)
		if len(competing) > 0 {
			return toolJSONResult(struct {
				store.Symbol
				AdvisoryWarnings []string `json:"advisory_warnings"`
			}{
				Symbol:           sym,
				AdvisoryWarnings: []string{fmt.Sprintf("symbol %s is also modified in active namespace(s): %s", args.SymbolID, strings.Join(competing, ", "))},
			})
		}
		return toolJSONResult(sym)

	case "symbol_delete":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID string `json:"intent_id"`
			SymbolID string `json:"symbol_id"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" || args.SymbolID == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: intent_id, symbol_id"}
		}
		if err := s.namespaces.DeleteSymbol(ctx, args.IntentID, args.SymbolID); err != nil {
			return toolErrorResult(err), nil
		}
		resp := map[string]any{"deleted": true, "intent_id": args.IntentID, "symbol_id": args.SymbolID}
		if competing, _ := s.namespaces.CompetingNamespacesForSymbol(ctx, args.IntentID, args.SymbolID); len(competing) > 0 {
			resp["advisory_warnings"] = []string{fmt.Sprintf("symbol %s is also modified in active namespace(s): %s", args.SymbolID, strings.Join(competing, ", "))}
		}
		return toolJSONResult(resp)

	case "symbol_revert":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID    string `json:"intent_id"`
			SymbolID    string `json:"symbol_id"`
			ChangeSetID string `json:"changeset_id"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" || args.SymbolID == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: intent_id, symbol_id"}
		}
		sym, err := s.namespaces.RevertSymbol(ctx, args.IntentID, args.SymbolID, args.ChangeSetID)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(sym)

	case "merge_simulate":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			NsA string `json:"ns_a"`
			NsB string `json:"ns_b"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.NsA == "" || args.NsB == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: ns_a, ns_b"}
		}
		res, err := merge.Simulate(ctx, s.namespaces, args.NsA, args.NsB)
		if err != nil && !errors.Is(err, merge.ErrSymbolCollision) && !errors.Is(err, merge.ErrContractConflict) {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res)

	case "merge_apply":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			NsA      string `json:"ns_a"`
			NsB      string `json:"ns_b"`
			TargetNS string `json:"target_ns"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.NsA == "" || args.NsB == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: ns_a, ns_b"}
		}
		res, err := merge.Apply(ctx, s.namespaces, args.NsA, args.NsB, args.TargetNS)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res)

	case "namespace_rebase":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID        string `json:"intent_id"`
			BaseChangeSetID string `json:"base_changeset_id"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: intent_id"}
		}
		res, err := s.namespaces.Rebase(ctx, args.IntentID, args.BaseChangeSetID)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res)

	case "history_why":
		var args struct {
			Target      string `json:"target"`
			SymbolID    string `json:"symbol_id"`
			ChangeSetID string `json:"changeset_id"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		target := args.Target
		if target == "" {
			target = args.SymbolID
		}
		if target == "" {
			target = args.ChangeSetID
		}
		if target == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: target"}
		}
		var history []store.ChangeSet
		if s.history != nil {
			var err error
			history, err = s.history.Why(ctx, target)
			if err != nil {
				return toolErrorResult(err), nil
			}
		} else if s.store != nil {
			provider := NewGraphHistoryProvider(s.store, filepath.Join(s.repoDir, ".svcs", "svcs.db"))
			var err error
			history, err = provider.Why(ctx, target)
			if err != nil {
				return toolErrorResult(err), nil
			}
		} else {
			return toolErrorResult(errors.New("history provider not configured")), nil
		}
		if history == nil {
			history = []store.ChangeSet{}
		}
		return toolJSONResult(history)

	case "namespace_verify":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID       string `json:"intent_id"`
			SourceDir      string `json:"source_dir"`
			TimeoutSeconds int    `json:"timeout_seconds"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: intent_id"}
		}
		srcDir := args.SourceDir
		if srcDir == "" {
			srcDir = s.repoDir
		}
		timeout := args.TimeoutSeconds
		if timeout == 0 {
			timeout = 30
		}
		proof, err := sandbox.VerifyNamespace(ctx, s.namespaces, args.IntentID, sandbox.VerifyOptions{
			SourceDir:      srcDir,
			TimeoutSeconds: timeout,
		})
		if err != nil {
			if errors.Is(err, sandbox.ErrInvalidTimeout) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			if proof.Command != "" || proof.Output != "" {
				return toolErrorResult(fmt.Errorf("%w\ncommand: %s\noutput:\n%s", err, proof.Command, proof.Output)), nil
			}
			return toolErrorResult(err), nil
		}
		return toolJSONResult(proof)

	case "namespace_list":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		list, err := s.namespaces.ListWithLeases(ctx)
		if err != nil {
			return toolErrorResult(err), nil
		}
		if list == nil {
			list = []namespace.NamespaceLeaseInfo{}
		}
		return toolJSONResult(list)

	case "namespace_discard":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID string `json:"intent_id"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required field: intent_id"}
		}
		if err := s.namespaces.Discard(ctx, args.IntentID); err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(map[string]any{
			"intent_id": args.IntentID,
			"discarded": true,
		})

	case "namespace_commit":
		if s.namespaces == nil {
			return toolErrorResult(errors.New("namespace manager not configured")), nil
		}
		var args struct {
			IntentID          string `json:"intent_id"`
			Intent            string `json:"intent"`
			ParentID          string `json:"parent_id"`
			VerificationProof string `json:"verification_proof"`
			AllowUnverified   bool   `json:"allow_unverified"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.IntentID == "" || args.Intent == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: intent_id, intent"}
		}
		cs, err := graph.CommitChangeSet(ctx, s.namespaces, args.IntentID, graph.ChangeSetOptions{
			ParentID:           args.ParentID,
			Intent:             args.Intent,
			VerificationProof:  args.VerificationProof,
			AllowUnverified:    args.AllowUnverified,
			RequireOverlayHash: true,
			CheckBaseDrift:     true,
		})
		if err != nil {
			if errors.Is(err, graph.ErrMissingIntent) {
				return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
			}
			return toolErrorResult(err), nil
		}
		return toolJSONResult(cs)

	case "plugin_call":
		var args struct {
			Plugin         string `json:"plugin"`
			Method         string `json:"method"`
			Params         any    `json:"params"`
			TimeoutSeconds int    `json:"timeout_seconds"`
		}
		if err := decodeToolArgs(rawArgs, &args); err != nil {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: err.Error()}
		}
		if args.Plugin == "" || args.Method == "" {
			return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "missing required fields: plugin, method"}
		}
		host, ok := s.plugins[args.Plugin]
		if !ok || host == nil {
			return toolErrorResult(fmt.Errorf("plugin %q not loaded", args.Plugin)), nil
		}
		timeout := 10 * time.Second
		if args.TimeoutSeconds > 0 {
			timeout = time.Duration(args.TimeoutSeconds) * time.Second
		}
		raw, err := host.Call(ctx, args.Method, args.Params, timeout)
		if err != nil {
			return toolErrorResult(err), nil
		}
		var parsed any
		if jsonErr := json.Unmarshal(raw, &parsed); jsonErr == nil {
			return toolJSONResult(parsed)
		}
		return CallToolResult{Content: []ToolContent{{Type: "text", Text: string(raw)}}}, nil

	default:
		return CallToolResult{}, &RPCError{
			Code:    ErrCodeMethodNotFound,
			Message: fmt.Sprintf("unknown tool: %s", name),
		}
	}
}

func decodeToolArgs(raw json.RawMessage, dst any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("invalid tool arguments: %w", err)
	}
	return nil
}

func toolJSONResult(v any) (CallToolResult, *RPCError) {
	b, err := json.Marshal(v)
	if err != nil {
		return CallToolResult{}, &RPCError{Code: ErrCodeInternal, Message: err.Error()}
	}
	return CallToolResult{
		Content: []ToolContent{{Type: "text", Text: string(b)}},
	}, nil
}

func toolErrorResult(err error) CallToolResult {
	return CallToolResult{
		Content: []ToolContent{{Type: "text", Text: err.Error()}},
		IsError: true,
	}
}
