# Task List: AST Graph Store & Parsers (`feat-01-ast-graph-store`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.
- **Decoupled Test Setup**: `test` tasks precede `feat` tasks.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write CLI smoke test for `svcs --help` and version entrypoint | `cmd/svcs/main_test.go` | None | Created `cmd/svcs/main_test.go` |
| [x] | TASK-02 | feat | Initialize Go module and CLI skeleton entrypoint | `go.mod`, `go.sum`, `cmd/svcs/main.go` | TASK-01 | `go vet`, `go test ./cmd/svcs/...` (3/3 PASS), `go build` exit 0 |
| [x] | TASK-03 | test | Write unit tests for SQLite WAL Store CRUD, Content Hash deduplication, and Symbol ID stability | `internal/store/sqlite_test.go` | TASK-02 | Created `internal/store/sqlite_test.go` |
| [x] | TASK-04 | feat | Implement Store interfaces and SQLite WAL schema/backend | `internal/store/store.go`, `internal/store/sqlite.go` | TASK-02, TASK-03 | `go vet`, `go test ./internal/store/...` (3/3 PASS) |
| [x] | TASK-05 | test | Write unit tests for Go & Python Tree-sitter symbol extraction, edges, and move/format stability | `internal/parser/parser_test.go` | TASK-04 | Created `internal/parser/parser_test.go` |
| [x] | TASK-06 | feat | Implement Go and Python `go-tree-sitter` adapters and normalized AST hashing | `internal/parser/parser.go`, `internal/parser/go_adapter.go`, `internal/parser/python_adapter.go` | TASK-04, TASK-05 | `go vet`, `go test ./internal/parser/...` (3/3 PASS) |
| [x] | TASK-07 | test | Write unit tests for `graph.query(symbol, depth)` traversal and boundary checks | `internal/graph/query_test.go` | TASK-06 | Created `internal/graph/query_test.go` |
| [x] | TASK-08 | feat | Implement `AST Graph` query engine with depth-bounded BFS traversal | `internal/graph/query.go` | TASK-06, TASK-07 | `go vet`, `go test ./internal/graph/...` (2/2 PASS) |
| [x] | TASK-09 | review | Run `go vet`, `go test -race`, and `go build` sensors across `feat-01` | `internal/store/`, `internal/parser/`, `internal/graph/` | TASK-08 | `go vet ./...`, `go test ./...` (11/11 PASS), `go build` exit 0 (note: `-race` skipped on Windows zig cc due to tsan WaitOnAddress link) |
