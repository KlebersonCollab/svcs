# Specification: AST Graph Store & Parsers (`feat-01-ast-graph-store`)

## 1. User Stories
- **US-1**: As an AI coding agent, I want to query the `AST Graph` for a `Symbol` up to depth `N`, so that I receive only relevant types, contracts, and callers without loading entire files.
- **US-2**: As a developer, I want `Symbol ID`s to remain stable when a function is reformatted or moved to another file, so that false conflicts and lost history are eliminated.

## 2. Business Rules & Invariants
- **BR-1**: Every parsed Go or Python top-level/member declaration (function, method, struct/class, interface/protocol, test) MUST have a unique `Symbol ID` and a SHA-256 `Content Hash` of its normalized AST.
- **BR-2**: Reformatting whitespace/indentation or moving a `Symbol` between files with an identical `Signature` and normalized AST MUST preserve its existing `Symbol ID`.
- **BR-3**: SQLite MUST operate in `WAL` mode with `foreign_keys = ON` and `busy_timeout >= 5000`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Parse Go & Python Symbols and Dependency Edges**
  - **Given** a repository containing a Go function `CalculateTax` and a Python test `test_calculate_tax` with a `calls` / `verifies` relationship
  - **When** the parser ingests both files into the `Store`
  - **Then** the `AST Graph` contains `Symbol` nodes for both declarations, a `verifies` edge from `test_calculate_tax` to `CalculateTax`, and `graph.query("CalculateTax", depth=2)` returns the exact subgraph in `< 50ms`.

### Input & Validation Scenarios
- **AC-2: Invalid Syntax or Unsupported Extension**
  - **Given** a file with unparseable syntax errors or an unsupported extension (e.g., `.rb`)
  - **When** ingestion is attempted
  - **Then** the parser returns a structured `ErrSyntaxParse` (with line/column) or `ErrUnsupportedLanguage` without corrupting existing `Store` state.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Formatting & File Move Preserves Symbol ID**
  - **Given** an indexed `Symbol` `ValidateOrder` in `order.go` with `Symbol ID` `sym_123`
  - **When** `order.go` is reformatted with `gofmt` and `ValidateOrder` is moved to `validation.go`
  - **Then** re-indexing updates the `contains` edge to `validation.go` while keeping `Symbol ID` equal to `sym_123`.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `language` | `["go", "python"]` | `["", "ruby", "unknown"]` |
| `depth` (`graph.query`) | `[0, 1, 2, 5]` | `[-1, 100]` |
| `file_content` | `["func Add(a, b int) int { return a + b }", "def add(a: int, b: int) -> int:\n    return a + b"]` | `["", "func Broken( {"]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Unit & Integration Tests | `go test -race ./internal/store/... ./internal/parser/... ./internal/graph/...` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
