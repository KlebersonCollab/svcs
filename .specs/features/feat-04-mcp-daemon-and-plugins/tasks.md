# Task List: MCP Daemon & Python Plugin Protocol (`feat-04-mcp-daemon-and-plugins`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write unit/protocol tests for MCP tool dispatcher (`graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, `history.why`) | `internal/mcp/server_test.go` | None | `go test -v ./internal/mcp/...` (3 tests, 4 subtests PASS) |
| [x] | TASK-02 | feat | Implement MCP tool registry, JSON-RPC dispatcher, and `stdio` transport | `internal/mcp/server.go`, `internal/mcp/tools.go` | TASK-01 | `go test -v ./internal/mcp/...` PASS in 2.102s |
| [x] | TASK-03 | test | Write integration tests for `Streamable HTTP` `/mcp` endpoint (session lifecycle, POST/GET/DELETE) | `internal/mcp/streamable_http_test.go` | TASK-02 | `go test -v ./internal/mcp/...` (5 tests PASS) |
| [x] | TASK-04 | feat | Implement `Streamable HTTP` transport per MCP 2025-03-26 spec and wire `svcs serve` CLI | `internal/mcp/streamable_http.go`, `cmd/svcs/main.go` | TASK-02, TASK-03 | `go test -v ./cmd/svcs/... ./internal/mcp/...` PASS |
| [x] | TASK-05 | test | Write tests for JSON-RPC stdio `Plugin` host (Python echo/lint plugin, timeout & crash recovery) | `internal/plugin/host_test.go`, `plugins/python-sdk/test_sdk.py` | TASK-04 | Red phase verified (`go test ./internal/plugin/...`) |
| [x] | TASK-06 | feat | Implement Go `Plugin` subprocess host and reference Python plugin SDK | `internal/plugin/host.go`, `plugins/python-sdk/svcs_plugin.py` | TASK-04, TASK-05 | `go test -v ./internal/plugin/...` (4/4 PASS); `unittest` (3/3 PASS) |
| [x] | TASK-07 | review | Run `go vet`, `go test -race`, `pytest`, and `go build` sensors across `feat-04` | `internal/mcp/`, `internal/plugin/`, `plugins/python-sdk/` | TASK-06 | `go vet` 0 errs; `go test -count=1` PASS (`cmd/svcs`, `internal/mcp`, `internal/plugin`); `go build ./cmd/svcs` OK; `unittest` 3/3 OK |
