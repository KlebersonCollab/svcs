# Specification: Multi-Language Tree-sitter AST Adapters (`feat-12-multilang-ast-adapters`)

## Acceptance Criteria (BDD)

### AC-1: C and C++ AST Symbol & Edge Extraction
- **Given** valid C (`.c`, `.h`) and C++ (`.cpp`, `.cc`, `.hpp`) source files
- **When** `ParseFile` parses them
- **Then** functions, structs, classes, and call edges are extracted with deterministic `ContentHash` (invariant to comments/whitespace) and accurate `StartLine`/`EndLine`
- **And** syntax errors return `ErrSyntaxParse`.
- **Sensor**: `go test -v ./internal/parser/...`

### AC-2: Rust AST Symbol & Edge Extraction
- **Given** valid Rust (`.rs`) source files containing `fn`, `struct`, `enum`, `trait`, `impl`, and `#[test]` functions
- **When** `ParseFile` parses them
- **Then** functions, types, traits, test symbols (`Kind: "test"`), and `calls`/`verifies` edges are extracted.
- **Sensor**: `go test -v ./internal/parser/...`

### AC-3: JavaScript & TypeScript/TSX AST Symbol & Edge Extraction
- **Given** valid JavaScript (`.js`, `.mjs`, `.jsx`) and TypeScript (`.ts`, `.tsx`) source files
- **When** `ParseFile` parses them
- **Then** functions, arrow/const functions, classes, interfaces/type aliases (TS), and call edges are extracted.
- **Sensor**: `go test -v ./internal/parser/...`

### AC-4: Lua AST Symbol & Edge Extraction
- **Given** valid Lua (`.lua`) source files with global/local function declarations and method definitions
- **When** `ParseFile` parses them
- **Then** functions and `calls` edges are extracted with normalized `ContentHash`.
- **Sensor**: `go test -v ./internal/parser/...`
