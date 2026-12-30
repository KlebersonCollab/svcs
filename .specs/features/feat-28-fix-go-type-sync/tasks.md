# Task List: Fix Go type_declaration Body Extraction and Scoped Sync Rendering — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | fix | Restore corrupted Go type declarations in bridge & graph | `internal/bridge/init.go`, `internal/bridge/sync.go`, `internal/graph/changeset.go` | None | Restored from `7d9e095`; `go test -count=1 ./...` 13/13 pass |
| [x] | TASK-02 | fix | Restore corrupted Go type declarations in graph & ignore | `internal/graph/history.go`, `internal/graph/query.go`, `internal/ignore/ignore.go` | TASK-01 | Restored from `7d9e095`; `go test -count=1 ./...` 13/13 pass |
| [x] | TASK-03 | fix | Restore corrupted Go type declarations in mcp (part 1) | `internal/mcp/history.go`, `internal/mcp/server.go`, `internal/mcp/server_test.go` | TASK-02 | Restored from `7d9e095`; `go test -count=1 ./...` 13/13 pass |
| [x] | TASK-04 | fix | Restore corrupted Go type declarations in mcp & merge | `internal/mcp/streamable_http.go`, `internal/mcp/tools.go`, `internal/merge/contract.go` | TASK-03 | Restored from `7d9e095`; `go test -count=1 ./...` 13/13 pass |
| [x] | TASK-05 | fix | Restore corrupted Go type declarations in merge, namespace & parser | `internal/merge/simulate.go`, `internal/namespace/manager.go`, `internal/parser/parser.go` | TASK-04 | Restored from `7d9e095`; `go test -count=1 ./...` 13/13 pass |
| [x] | TASK-06 | fix | Restore corrupted Go type declarations in plugin & sandbox | `internal/plugin/host.go`, `internal/sandbox/materialize.go`, `internal/sandbox/runner.go` | TASK-05 | Restored from `7d9e095`; `go test -count=1 ./...` 13/13 pass |
| [x] | TASK-07 | fix | Restore corrupted Go type declarations in store & ui | `internal/store/sqlite.go`, `internal/store/store.go`, `internal/ui/server.go` | TASK-06 | Restored from `7d9e095`; `go test -count=1 ./...` 13/13 pass |
| [x] | TASK-08 | test | Add regression tests for Go `type_declaration` body extraction (standalone & grouped) and scoped `sync` rendering | `internal/parser/parser_test.go`, `internal/bridge/sync_test.go` | TASK-07 | Added `TestParseGoTypeDeclarationBody` & `TestSyncPreservesGoTypeDeclarationsAndScopesToChangedFiles` |
| [x] | TASK-09 | fix | Fix `extractGoType` in `go_adapter.go` to include `type ` for standalone `type_declaration` and scope `renderStoreFilesToDisk` in `sync.go` to changed files | `internal/parser/go_adapter.go`, `internal/bridge/sync.go` | TASK-08 | `.\scripts\svcs-dev.ps1 -Task all` exit 0 (13/13 packages pass) |
| [x] | TASK-10 | docs | Update `STATE.md` with current post-`feat-28` status and run full build, test, and SDD review sensors | `.specs/project/STATE.md` | TASK-09 | `verify-sdd-integrity.js` & `check-spec-drift.js --working-tree` pass |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
