# Task List: Resolve Remaining Audit Gaps 1, 2, 4, 5 — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add unit tests for plugin respawn/stderr, config loading, overlay IDs/tombstones, move+edit ID stability, and homonymous edge resolution | `internal/plugin/host_test.go`, `cmd/svcs/main_test.go`, `internal/store/sqlite_test.go`, `internal/namespace/namespace_test.go`, `internal/graph/query_test.go` | None | `go test -count=1 ./...` |
| [x] | TASK-02 | feat | Implement plugin host stderr/respawn, production plugin wiring in svcs serve, overlay ID unification + tombstones, move+edit ID stability, and edge disambiguation | `internal/plugin/host.go`, `internal/ui/server.go`, `internal/mcp/server.go`, `internal/mcp/tools.go`, `cmd/svcs/main.go`, `internal/store/sqlite.go`, `internal/namespace/manager.go`, `internal/namespace/patch.go`, `internal/graph/changeset.go`, `internal/graph/query.go`, `internal/merge/simulate.go`, `docs/diagnostics/svcs-gap-audit.html` | TASK-01 | `go test -count=1 ./...` |
| [x] | TASK-03 | review | Audit implementation against gap audit items 1, 2, 4, 5 and run full sensor gate | `.specs/features/feat-24-audit-gaps-1245/tasks.md` | TASK-02 | `verify-sdd-integrity.js` + `svcs-hook.test.js` |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
