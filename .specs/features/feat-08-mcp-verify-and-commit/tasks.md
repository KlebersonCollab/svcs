# Task List: MCP Verify & Commit Lifecycle (`feat-08-mcp-verify-and-commit`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write MCP protocol tests for `namespace.verify` and `namespace.commit` (AC-1, AC-2, AC-3) | `internal/mcp/verify_commit_test.go` | None | Created `internal/mcp/verify_commit_test.go` |
| [x] | TASK-02 | feat | Register `namespace.verify` and `namespace.commit` in MCP server & tools | `internal/mcp/server.go`, `internal/mcp/tools.go` | TASK-01 | `go vet`, `go test ./internal/mcp/...` (7/7 PASS) |
| [x] | TASK-03 | feat | Add new MCP tools to Cockpit UI status and wire `--repo-dir` in `svcs serve` | `internal/ui/server.go`, `cmd/svcs/main.go` | TASK-02 | `go test ./internal/ui/... ./cmd/svcs/...` PASS |
| [x] | TASK-04 | review | Rebuild `.svcs/bin/svcs.exe` and run full Go + Python + SDD integrity suite | `internal/mcp/`, `internal/ui/`, `cmd/svcs/` | TASK-03 | `go vet ./...`, `go test -count=1 ./...` (13/13 pkgs PASS), `.svcs/bin/svcs.exe` built, `python unittest` (3/3 PASS), `verify-sdd-integrity.js` OK |
