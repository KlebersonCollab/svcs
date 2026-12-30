# Task List: CLI Subcommands: status, query, verify — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add CLI tests for status, query, and verify subcommands | `cmd/svcs/main_test.go` | None | TestCLIHelpAndVersion, TestCLIStatusQueryVerify pass |
| [x] | TASK-02 | feat | Implement runStatus, runQuery, and runVerify in svcs CLI | `cmd/svcs/main.go` | TASK-01 | svcs status/query/verify verified via CLI |
| [x] | TASK-03 | review | Run go test ./cmd/svcs and verify CLI output | `cmd/svcs/main_test.go`, `cmd/svcs/main.go` | TASK-02 | svcs-dev.ps1 -Task test (13/13 Go pkgs) + Node/Python/SDD pass |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
