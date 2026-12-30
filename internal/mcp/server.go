package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/plugin"
	"github.com/kleber/svcs/internal/store"
)

const (
	ProtocolVersion = "2025-03-26"
	ServerName      = "svcs"
	ServerVersion   = "0.1.0-dev"

	ErrCodeParse          = -32700
	ErrCodeInvalidRequest = -32600
	ErrCodeMethodNotFound = -32601
	ErrCodeInvalidParams  = -32602
	ErrCodeInternal       = -32603
)

// RPCError represents a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// ServerOptions configures optional MCP Server runtime behavior.
type ServerOptions struct {
	RepoDir string
	Plugins map[string]*plugin.Host
}

// Server dispatches MCP JSON-RPC 2.0 requests over stdio or Streamable HTTP.
type Server struct {
	store      store.Store
	namespaces *namespace.Manager
	history    HistoryProvider
	repoDir    string
	plugins    map[string]*plugin.Host
	tools      []ToolDefinition
}

// NewServer constructs an MCP Server backed by store, namespace manager, and optional HistoryProvider.
func NewServer(st store.Store, mgr *namespace.Manager, hist HistoryProvider) *Server {
	return NewServerWithOptions(st, mgr, hist, ServerOptions{})
}

// NewServerWithOptions constructs an MCP Server with explicit ServerOptions.
func NewServerWithOptions(st store.Store, mgr *namespace.Manager, hist HistoryProvider, opts ServerOptions) *Server {
	repoDir := opts.RepoDir
	if repoDir == "" {
		repoDir = "."
	}
	return &Server{
		store:      st,
		namespaces: mgr,
		history:    hist,
		repoDir:    repoDir,
		plugins:    opts.Plugins,
		tools:      defaultTools(),
	}
}

// HandleRaw processes a single JSON-RPC 2.0 request and returns the serialized response bytes.
func (s *Server) HandleRaw(ctx context.Context, raw []byte) []byte {
	resp, _ := s.HandleJSON(ctx, raw)
	return resp
}

// HandleJSON processes a single JSON-RPC 2.0 request and returns the serialized response.
// For notifications (no id), the second return value is false.
func (s *Server) HandleJSON(ctx context.Context, raw []byte) ([]byte, bool) {
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return marshalRPCResponse(jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &RPCError{Code: ErrCodeParse, Message: "parse error"},
		}), true
	}

	isNotification := len(req.ID) == 0
	if req.JSONRPC != "2.0" || req.Method == "" {
		if isNotification {
			return nil, false
		}
		return marshalRPCResponse(jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      normalizeID(req.ID),
			Error:   &RPCError{Code: ErrCodeInvalidRequest, Message: "invalid json-rpc 2.0 request"},
		}), true
	}

	if isNotification {
		return nil, false
	}

	result, rpcErr := s.dispatch(ctx, req.Method, req.Params)
	resp := jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      normalizeID(req.ID),
	}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return marshalRPCResponse(resp), true
}

func (s *Server) dispatch(ctx context.Context, method string, params json.RawMessage) (any, *RPCError) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    ServerName,
				"version": ServerVersion,
			},
		}, nil

	case "ping":
		return map[string]any{}, nil

	case "tools/list":
		return map[string]any{
			"tools": s.tools,
		}, nil

	case "tools/call":
		var callParams struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(params, &callParams); err != nil || callParams.Name == "" {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "invalid tools/call params"}
		}
		res, rpcErr := s.callTool(ctx, callParams.Name, callParams.Arguments)
		if rpcErr != nil {
			return nil, rpcErr
		}
		return res, nil

	default:
		return nil, &RPCError{
			Code:    ErrCodeMethodNotFound,
			Message: fmt.Sprintf("method not found: %s", method),
		}
	}
}

// ServeStdio reads newline-delimited JSON-RPC 2.0 messages from in and writes responses to out.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		resp, ok := s.HandleJSON(ctx, []byte(line))
		if !ok {
			continue
		}
		if _, err := fmt.Fprintf(out, "%s\n", resp); err != nil {
			return fmt.Errorf("write stdio response: %w", err)
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read stdio: %w", err)
	}
	return nil
}

func normalizeID(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return json.RawMessage("null")
	}
	return id
}

func marshalRPCResponse(resp jsonRPCResponse) []byte {
	b, err := json.Marshal(resp)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"internal marshal error"}}`)
	}
	return b
}
