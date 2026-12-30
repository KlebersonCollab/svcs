# Task List: Multi-Language Tree-sitter AST Adapters (`feat-12-multilang-ast-adapters`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | feat | Implement C AST adapter (`parseC`) and unit tests | `internal/parser/c_adapter.go`, `internal/parser/c_adapter_test.go` | None | `TestParseC_*` (3/3 PASS) |
| [x] | TASK-02 | feat | Implement C++ AST adapter (`parseCPP`) and unit tests | `internal/parser/cpp_adapter.go`, `internal/parser/cpp_adapter_test.go` | None | `TestParseCPP*` (3/3 PASS) |
| [x] | TASK-03 | feat | Implement Rust AST adapter (`parseRust`) and unit tests | `internal/parser/rust_adapter.go`, `internal/parser/rust_adapter_test.go` | None | `TestParseRust*` (2/2 PASS) |
| [x] | TASK-04 | feat | Implement JavaScript AST adapter (`parseJS`) and unit tests | `internal/parser/js_adapter.go`, `internal/parser/js_adapter_test.go` | None | `TestParseJS_*` (3/3 PASS) |
| [x] | TASK-05 | feat | Implement TypeScript/TSX AST adapter (`parseTS`) and unit tests | `internal/parser/ts_adapter.go`, `internal/parser/ts_adapter_test.go` | None | `TestParseTS*` (3/3 PASS) |
| [x] | TASK-06 | feat | Implement Lua AST adapter (`parseLua`) and unit tests | `internal/parser/lua_adapter.go`, `internal/parser/lua_adapter_test.go` | None | `TestParseLua*` (3/3 PASS) |
| [x] | TASK-07 | feat | Wire all 6 language adapters into `ParseFile` in `internal/parser/parser.go`, rebuild `.svcs/bin/svcs.exe`, and run full test suite | `internal/parser/parser.go`, `.specs/project/STATE.md` | TASK-01, TASK-02, TASK-03, TASK-04, TASK-05, TASK-06 | `go vet ./...`, `go test -count=1 ./...` (13/13 PASS), `node --test` (6/6 PASS), `python unittest` (3/3 PASS), `verify-sdd-integrity.js` OK |
