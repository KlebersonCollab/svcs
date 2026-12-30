# Task List: Polyglot Sandbox Runner and Config Wiring — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add unit tests for `sym.Kind == "test"`, `.svcs/config.json` loading, polyglot dispatch, and UI symbol limit > 500 | `internal/sandbox/sandbox_test.go`, `internal/ui/server_test.go` | None | `go test -v -count=1 ./internal/sandbox/... ./internal/ui/...` PASS (7/7 sandbox, 3/3 ui) |
| [x] | TASK-02 | feat | Update `isTestSymbol`, `.svcs/config.json` loading, polyglot test dispatch, and `sanitizedEnv` runtime env forwarding | `internal/sandbox/runner.go` | TASK-01 | `go test -v -count=1 ./internal/sandbox/...` PASS (9.809s) |
| [x] | TASK-03 | feat | Use safe file copy in `LinkOrCopyFile` and detect Go package name in `renderNewFile` | `internal/sandbox/materialize.go` | TASK-02 | `go test -v -count=1 ./internal/sandbox/...` PASS (9.809s) |
| [x] | TASK-04 | feat | Increase `readAllSymbols` limit to 5000 and `readAllChangeSets` limit to 1000 | `internal/ui/server.go` | TASK-01 | `go test -v -count=1 ./internal/ui/...` PASS (5.744s) |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
