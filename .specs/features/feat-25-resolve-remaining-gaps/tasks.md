# Task List: Resolve Remaining 3 Open Audit Gaps — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add unit tests for StreamableHTTPHandler batch/TTL/SSE, symbol_delete MCP tool, and canonical SemanticDiff file deletion | `internal/mcp/streamable_http_test.go`, `internal/mcp/lifecycle_test.go`, `internal/bridge/sync_test.go` | None | `go test -count=1 ./...` |
| [x] | TASK-02 | feat | Implement StreamableHTTPHandler TTL/batch/SSE push, symbol_delete MCP tool, canonical removeDeletedDiffFiles, and update audit diagnostic | `internal/mcp/streamable_http.go`, `internal/mcp/tools.go`, `internal/ui/server.go`, `internal/bridge/sync.go`, `docs/diagnostics/svcs-gap-audit.html` | TASK-01 | `go test -count=1 ./...` |
| [x] | TASK-03 | review | Run full Go, JS hook, SDD integrity, and spec drift sensor gates | `.specs/features/feat-25-resolve-remaining-gaps/tasks.md` | TASK-02 | `verify-sdd-integrity.js` + `check-spec-drift.js` |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
