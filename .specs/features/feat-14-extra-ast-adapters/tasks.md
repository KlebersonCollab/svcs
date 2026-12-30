# Task List: Extra Tree-sitter AST Adapters (`feat-14-extra-ast-adapters`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | feat | Implement Java AST adapter (`parseJava`) and unit tests | `internal/parser/java_adapter.go`, `internal/parser/java_adapter_test.go` | None | `TestParseJava*` (2/2 PASS) |
| [x] | TASK-02 | feat | Implement C# AST adapter (`parseCSharp`) and unit tests | `internal/parser/csharp_adapter.go`, `internal/parser/csharp_adapter_test.go` | None | `TestParseCSharp*` (4/4 PASS) |
| [x] | TASK-03 | feat | Implement PHP AST adapter (`parsePHP`) and unit tests | `internal/parser/php_adapter.go`, `internal/parser/php_adapter_test.go` | None | `TestParsePHP*` (2/2 PASS) |
| [x] | TASK-04 | feat | Implement Ruby AST adapter (`parseRuby`) and unit tests | `internal/parser/ruby_adapter.go`, `internal/parser/ruby_adapter_test.go` | None | `TestParseRuby*` (3/3 PASS) |
| [x] | TASK-05 | feat | Implement SQL AST adapter (`parseSQL`) and unit tests | `internal/parser/sql_adapter.go`, `internal/parser/sql_adapter_test.go` | None | `TestParseSQL*` (3/3 PASS) |
| [x] | TASK-06 | feat | Implement Bash AST adapter (`parseBash`) and unit tests | `internal/parser/bash_adapter.go`, `internal/parser/bash_adapter_test.go` | None | `TestParseBash*` (3/3 PASS) |
| [x] | TASK-07 | feat | Wire all 6 language adapters into `ParseFile` in `internal/parser/parser.go`, update unsupported-extension fixture in `parser_test.go`, rebuild `.svcs/bin/svcs.exe`, and run full test suite | `internal/parser/parser.go`, `internal/parser/parser_test.go`, `.specs/project/STATE.md` | TASK-01, TASK-02, TASK-03, TASK-04, TASK-05, TASK-06 | `go vet ./...`, `go test -count=1 ./...` (13/13 PASS), `node --test` (6/6 PASS), `python unittest` (3/3 PASS), `verify-sdd-integrity.js` OK |
