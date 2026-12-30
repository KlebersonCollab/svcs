# Task List: CoW Namespaces & Semantic Merge (`feat-02-cow-namespaces-merge`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write unit tests for CoW `Intent Namespace` fork, overlay isolation, and `symbol.patch` syntax gate | `internal/namespace/namespace_test.go` | None | `go test -v ./internal/namespace/...` (3/3 PASS) |
| [x] | TASK-02 | feat | Implement `Intent Namespace` CoW manager and `symbol.patch` with Tree-sitter validation | `internal/namespace/manager.go`, `internal/namespace/patch.go` | TASK-01 | `go vet ./internal/namespace/...` & `go test -v ./internal/namespace/...` (PASS) |
| [x] | TASK-03 | test | Write unit tests for disjoint same-file merges, symbol collisions, and `Contract Conflict` detection | `internal/merge/simulate_test.go` | TASK-02 | `go test -v -count=1 ./internal/merge/...` (3/3 PASS) |
| [x] | TASK-04 | feat | Implement Optimistic Contract Locking and `merge.simulate` conflict analyzer | `internal/merge/simulate.go`, `internal/merge/contract.go` | TASK-02, TASK-03 | `go vet ./internal/merge/...` & `go test -v -count=1 ./internal/merge/...` (PASS) |
| [x] | TASK-05 | review | Run `go vet`, `go test -race`, and `go build` sensors across `feat-02` | `internal/namespace/`, `internal/merge/` | TASK-04 | `go vet` 0 errors; `go test -v -count=1 ./internal/namespace/... ./internal/merge/...` (6/6 PASS); `go build -o "$env:TEMP\svcs_f2.exe" ./cmd/svcs` (exit 0) |
