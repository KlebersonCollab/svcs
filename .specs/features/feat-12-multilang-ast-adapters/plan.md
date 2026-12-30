# Implementation Plan: Multi-Language Tree-sitter AST Adapters (`feat-12-multilang-ast-adapters`)

## 1. Problem Statement & Motivation
SVCS currently supports only Go (`.go`) and Python (`.py`) in `internal/parser/parser.go`. To support polyglot repositories, SVCS needs native Tree-sitter AST adapters for the primary systems, web, and scripting languages using the grammars already bundled in `github.com/smacker/go-tree-sitter`: **C**, **C++**, **Rust**, **JavaScript**, **TypeScript/TSX**, and **Lua**.

## 2. Proposed Solution
1. Implement 6 dedicated AST adapters in `internal/parser/`, each extracting top-level symbols (functions, methods, structs/classes/interfaces/enums/traits), normalized `ContentHash`, `Signature`, line ranges, and `calls`/`verifies` `RawEdge`s:
   - `c_adapter.go` + `c_adapter_test.go` (`.c`, `.h` via `go-tree-sitter/c`)
   - `cpp_adapter.go` + `cpp_adapter_test.go` (`.cpp`, `.cc`, `.cxx`, `.hpp`, `.hh`, `.hxx` via `go-tree-sitter/cpp`)
   - `rust_adapter.go` + `rust_adapter_test.go` (`.rs` via `go-tree-sitter/rust`)
   - `js_adapter.go` + `js_adapter_test.go` (`.js`, `.mjs`, `.cjs`, `.jsx` via `go-tree-sitter/javascript`)
   - `ts_adapter.go` + `ts_adapter_test.go` (`.ts`, `.mts`, `.cts`, `.tsx` via `go-tree-sitter/typescript/typescript` & `typescript/tsx`)
   - `lua_adapter.go` + `lua_adapter_test.go` (`.lua` via `go-tree-sitter/lua`)
2. Register all new extensions in `ParseFile` inside `internal/parser/parser.go`.

## 3. Scope & File Boundaries
- `internal/parser/c_adapter.go`, `internal/parser/c_adapter_test.go`
- `internal/parser/cpp_adapter.go`, `internal/parser/cpp_adapter_test.go`
- `internal/parser/rust_adapter.go`, `internal/parser/rust_adapter_test.go`
- `internal/parser/js_adapter.go`, `internal/parser/js_adapter_test.go`
- `internal/parser/ts_adapter.go`, `internal/parser/ts_adapter_test.go`
- `internal/parser/lua_adapter.go`, `internal/parser/lua_adapter_test.go`
- `internal/parser/parser.go`
- `.specs/project/STATE.md`
