# Specification: MCP Daemon & Python Plugin Protocol (`feat-04-mcp-daemon-and-plugins`)

## 1. User Stories
- **US-1**: As an AI IDE or agent, I want to connect to SVCS over `stdio` or `Streamable HTTP` MCP, so that I can invoke `graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, and `history.why` natively.
- **US-2**: As a Python developer, I want to write a `Plugin` in Python communicating over JSON-RPC stdio, so that I can add custom semantic analyzers or language extractors without modifying the Go core.

## 2. Business Rules & Invariants
- **BR-1**: The HTTP transport MUST implement MCP `Streamable HTTP` on a single `/mcp` endpoint (supporting `Mcp-Session-Id` and `POST`/`GET`/`DELETE`), NOT legacy dual-endpoint SSE.
- **BR-2**: Plugin crashes or timeouts MUST NOT crash the Go `MCP Daemon`; failed plugin calls return a structured JSON-RPC error and restart/evict the unhealthy worker.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: MCP Tool Execution Over Streamable HTTP & stdio**
  - **Given** `svcs serve --http 127.0.0.1:0` is running
  - **When** an MCP client initializes a session via `POST /mcp` and invokes `graph.query` and `namespace.fork`
  - **Then** the server returns valid JSON-RPC 2.0 tool results with `Mcp-Session-Id` and zero syntax/schema errors.

### Input & Validation Scenarios
- **AC-2: Unknown MCP Tool or Malformed Arguments**
  - **Given** an active MCP session
  - **When** a client calls an unknown tool or omits required fields (e.g., `symbol_id`)
  - **Then** the server returns standard JSON-RPC `-32601` (Method not found) or `-32602` (Invalid params).

### Edge Cases & Exceptions (Resilience)
- **AC-3: Python Plugin Process Timeout / Crash Recovery**
  - **Given** a registered Python `Plugin` that hangs or exits with code 1
  - **When** SVCS dispatches a `semantic_lint` request with a 2s timeout
  - **Then** SVCS cancels the request, cleans up the subprocess, and returns a graceful `ErrPluginTimeout` / `ErrPluginCrashed` without panicking.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `transport` | `["stdio", "streamable-http"]` | `["legacy-sse", ""]` |
| `plugin_timeout_ms` | `[500, 2000, 5000]` | `[0, -100]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Go Tests | `go test -race ./internal/mcp/... ./internal/plugin/...` | 100% pass |
| Python SDK Tests | `pytest plugins/python-sdk/` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
