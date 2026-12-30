# Specification: MCP Tool Names Compatibility (Underscore) (`feat-09-mcp-tool-names-underscore`)

## Acceptance Criteria (BDD)

### AC-1: Canonical Underscore Tool Names Conform to MCP Host Regex
- **Given** an initialized SVCS MCP server (`internal/mcp`)
- **When** a client invokes `tools/list`
- **Then** all 7 tools are returned with underscore-separated names: `graph_query`, `namespace_fork`, `symbol_patch`, `merge_simulate`, `history_why`, `namespace_verify`, `namespace_commit`
- **And** every tool name matches `^[a-zA-Z0-9_-]{1,64}$` (and with `mcp_svcs_` prefix still matches `^[a-zA-Z0-9_-]{1,64}$`).
- **Sensor**: `go test -v -run TestStdioInitializeAndToolsList ./internal/mcp/...`

### AC-2: Underscore Tool Invocation & Legacy Dot Alias Compatibility
- **Given** an initialized SVCS MCP server with an indexed symbol and namespace manager
- **When** a client invokes `tools/call` using canonical underscore names (e.g., `graph_query`, `namespace_fork`, `symbol_patch`, `merge_simulate`, `history_why`, `namespace_verify`, `namespace_commit`)
- **Then** each tool executes and returns a valid non-error `CallToolResult`
- **And** when a client invokes `tools/call` using legacy dot-separated names (e.g., `graph.query`, `namespace.fork`)
- **Then** the server normalizes the name and executes the same handler without error.
- **Sensor**: `go test -v ./internal/mcp/...`

### AC-3: Cockpit UI & Documentation Consistency
- **Given** the Cockpit UI `/api/status` endpoint (`internal/ui/server.go`) and `AGENTS.override.md`
- **When** `/api/status` is queried
- **Then** `mcp_tools` lists the 7 canonical underscore tool names
- **And** `AGENTS.override.md` documents the canonical underscore tool names.
- **Sensor**: `go test -count=1 ./...` and `.\.svcs\bin\svcs.exe serve` stdio `tools/list` verification.
