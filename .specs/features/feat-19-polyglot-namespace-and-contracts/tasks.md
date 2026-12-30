# Task List: Polyglot Namespace Patching and Contract Checks — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | feat | Extend `languageFromPath` to 14 languages, add snippet wrappers in `parseSymbolSnippet`, and match `Kind`+`Name` in `PatchSymbol` | `internal/namespace/patch.go` | None | `go test -v -count=1 ./internal/namespace/...` PASS (4/4) |
| [x] | TASK-02 | feat | Fix Python `self`/`cls` param counting, handle non-callable symbols cleanly, and extend `callSiteArgCounts` to JS/TS, Rust, C/C++, Java, C#, Lua, PHP, Ruby | `internal/merge/contract.go` | TASK-01 | `go test -v -count=1 ./internal/merge/...` PASS (5/5) |
| [x] | TASK-03 | test | Add unit tests for polyglot `AddSymbol`/`PatchSymbol`, Python `self`/`cls` & non-callable contracts, and JS/TS/Rust call-site contract checks | `internal/namespace/namespace_test.go`, `internal/merge/simulate_test.go` | TASK-01, TASK-02 | `go test -v -count=1 ./internal/namespace/... ./internal/merge/...` PASS |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
