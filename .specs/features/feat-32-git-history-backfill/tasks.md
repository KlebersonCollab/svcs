# Task List: Git History Backfill for history_why — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add tests for Git history backfill and sync ChangeSet ingestion | `internal/bridge/backfill_test.go` | None | 3 tests in backfill_test.go pass |
| [x] | TASK-02 | feat | Implement BackfillGitHistory, Sync commit ingestion, and Init options | `internal/bridge/backfill.go`, `internal/bridge/sync.go`, `internal/bridge/init.go` | TASK-01 | init --backfill-history + history_why verified |
| [x] | TASK-03 | review | Run go test ./internal/bridge ./internal/mcp and verify history_why | `internal/bridge/backfill_test.go`, `internal/bridge/backfill.go`, `internal/bridge/sync.go`, `internal/bridge/init.go` | TASK-02 | svcs-dev.ps1 -Task test + history_why(CommitChangeSet/runServe) verified |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
