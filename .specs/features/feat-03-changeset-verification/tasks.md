# Task List: Structured ChangeSets & Verification Sandbox (`feat-03-changeset-verification`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write unit tests for `Semantic Diff` generation and `history.why(symbol_id)` lineage queries | `internal/graph/changeset_test.go` | None | `go test -v -count=1 ./internal/graph/...` (3 new tests PASS) |
| [x] | TASK-02 | feat | Implement 3-block `ChangeSet` builder, `Semantic Diff` generator, and `history.why` | `internal/graph/changeset.go`, `internal/graph/history.go` | TASK-01 | `go vet ./internal/graph/...` + `go test -v -count=1 ./internal/graph/...` PASS (5/5) |
| [x] | TASK-03 | test | Write tests for `Ephemeral Workspace` materialization, hardlink fallback, scoped test execution, and cleanup | `internal/sandbox/sandbox_test.go` | TASK-02 | `go test -v -count=1 ./internal/sandbox/...` (3 new tests PASS) |
| [x] | TASK-04 | feat | Implement `Ephemeral Workspace` materializer and subgraph-scoped `Verification Proof` runner | `internal/sandbox/materialize.go`, `internal/sandbox/runner.go` | TASK-02, TASK-03 | `go vet ./internal/sandbox/...` + `go test -v -count=1 ./internal/sandbox/...` PASS (3/3) |
| [x] | TASK-05 | review | Run `go vet`, `go test -race`, and `go build` sensors across `feat-03` | `internal/graph/`, `internal/sandbox/` | TASK-04 | `go vet ./internal/graph/... ./internal/sandbox/...` (exit 0); `go test -v -count=1 ./internal/graph/... ./internal/sandbox/...` PASS (`internal/graph` 5/5, `internal/sandbox` 3/3) |
