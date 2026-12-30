# Task List: Remove Deleted Files From AST Graph on `svcs sync` (`feat-15-sync-delete-cleanup`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add `TestSyncRemovesDeletedFilesFromGraph` in `internal/bridge/sync_test.go` | `internal/bridge/sync_test.go` | None | Added `TestSyncRemovesDeletedFilesFromGraph` (PASS) |
| [x] | TASK-02 | feat | Prune deleted files from `svcs.db` in `internal/bridge/sync.go` | `internal/bridge/sync.go` | TASK-01 | Implemented `pruneDeletedFile` on `os.ErrNotExist` |
| [x] | TASK-03 | review | Rebuild `.svcs/bin/svcs.exe`, run full Go/Node/Python/SDD test suite, and update `.specs/project/STATE.md` | `.specs/project/STATE.md`, `internal/bridge/sync.go` | TASK-02 | `go vet ./...`, `go test -count=1 ./...` (13/13 PASS), `.svcs/bin/svcs.exe` rebuilt |
