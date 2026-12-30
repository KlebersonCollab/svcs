# Task List: Prune Stale Files on `svcs init` Re-run (`feat-16-init-prune-stale-files`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add `TestInitPrunesStaleFilesFromExistingDB` in `internal/bridge/init_test.go` | `internal/bridge/init_test.go` | None | Added `TestInitPrunesStaleFilesFromExistingDB` (PASS) |
| [x] | TASK-02 | feat | Prune stale `file_path` entries from `.svcs/svcs.db` during `bridge.Init` | `internal/bridge/init.go` | TASK-01 | Implemented `pruneStaleFilesOnInit` reusing `pruneDeletedFile` |
| [x] | TASK-03 | review | Rebuild `.svcs/bin/svcs.exe`, run full Go test suite, and update `.specs/project/STATE.md` | `.specs/project/STATE.md`, `internal/bridge/init.go` | TASK-02 | `go vet ./...`, `go test -count=1 ./...` (13/13 PASS), `.svcs/bin/svcs.exe` rebuilt |
