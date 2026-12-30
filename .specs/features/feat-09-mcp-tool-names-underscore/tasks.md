# Task List: MCP Tool Names Compatibility (Underscore) (`feat-09-mcp-tool-names-underscore`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Update `tools/list` test expectations to underscore names, assert `^[a-zA-Z0-9_-]{1,64}$` compliance, and add underscore + dot-alias `tools/call` test | `internal/mcp/server_test.go` | None | Added regex check + `TestServerToolCallsUnderscoreNames` |
| [x] | TASK-02 | feat | Rename canonical tool definitions to underscore in `defaultTools()` and normalize `.` to `_` in `callTool()` | `internal/mcp/tools.go` | TASK-01 | `go test -v ./internal/mcp/...` (8/8 PASS) |
| [x] | TASK-03 | feat | Update Cockpit UI `defaultMCPTools` and `AGENTS.override.md` MCP workflow instructions to canonical underscore names | `internal/ui/server.go`, `AGENTS.override.md` | TASK-02 | Updated `internal/ui/server.go` and `AGENTS.override.md` |
| [x] | TASK-04 | review | Rebuild `.svcs/bin/svcs.exe`, run full Go/Python/SDD verification sensors, and update `.specs/project/STATE.md` | `.specs/project/STATE.md`, `internal/mcp/tools.go`, `internal/ui/server.go` | TASK-03 | `go vet ./...`, `go test -count=1 ./...` (13/13 PASS), `.svcs/bin/svcs.exe` rebuilt, `python unittest` (3/3 PASS), `verify-sdd-integrity.js` + `check-spec-drift.js` OK |
