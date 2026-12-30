# Task List: Bridge Sync Surgical Render and Init Safety — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add unit tests for preserving LastChangeSetID on re-init, .svcsignore in Git mode, exact-line ensureGitExclude | `internal/bridge/init_test.go` | None | `go test -v -count=1 ./internal/bridge/...` (17/17 PASS) |
| [x] | TASK-02 | test | Add unit tests for surgical line-range splicing, .svcsignore in Sync diff, and strict isProofVerified | `internal/bridge/sync_test.go` | TASK-01 | `go test -v -count=1 ./internal/bridge/...` (17/17 PASS) |
| [x] | TASK-03 | feat | Preserve LastChangeSetID on re-init, apply ignore.LoadFromDir in gitTrackedFiles, and exact-line ensureGitExclude | `internal/bridge/init.go` | TASK-01 | `go test -v -count=1 ./internal/bridge/...` (17/17 PASS) |
| [x] | TASK-04 | feat | Implement surgical line-range splicing in renderStoreFilesToDisk, .svcsignore in gitDiffFiles, and strict isProofVerified | `internal/bridge/sync.go` | TASK-02, TASK-03 | `go test -v -count=1 ./internal/bridge/...` (17/17 PASS) |
| [x] | TASK-05 | review | Run bridge test suite and verify all ACs pass | `internal/bridge/init_test.go`, `internal/bridge/sync_test.go`, `internal/bridge/init.go`, `internal/bridge/sync.go` | TASK-04 | `ok github.com/kleber/svcs/internal/bridge 14.937s` (17/17 PASS) |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
