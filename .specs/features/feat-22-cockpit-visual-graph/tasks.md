# Task List: Interactive Visual AST Graph in Cockpit UI (`feat-22-cockpit-visual-graph`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add `TestCockpitGraphReturnsEdges` in `internal/ui/server_test.go` | `internal/ui/server_test.go` | None | `TestCockpitGraphReturnsEdges` PASS |
| [x] | TASK-02 | feat | Add `readAllEdges` and include `"edges"` in `/api/graph` in `internal/ui/server.go` | `internal/ui/server.go` | TASK-01 | `internal/ui` (4/4 PASS) |
| [x] | TASK-03 | feat | Build interactive `<canvas>` AST Graph view + inspector + Table toggle in `internal/ui/static/index.html` | `internal/ui/static/index.html` | TASK-02 | Embedded in `static/index.html` |
| [x] | TASK-04 | review | Rebuild `.svcs/bin/svcs.exe`, run full test suite, commit, and sync SVCS | `.specs/project/STATE.md`, `internal/ui/server.go` | TASK-03 | `go vet ./...`, `go test -count=1 ./...` PASS |
