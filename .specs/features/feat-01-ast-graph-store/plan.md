# Plan: AST Graph Store & Parsers (`feat-01-ast-graph-store`)

## 1. Problem Statement & Motivation
Traditional VCS stores opaque text blobs, making it impossible to track individual code symbols across formatting changes or file moves, and forcing AI agents to read entire files to understand dependencies. SVCS needs a content-addressed `AST Graph` stored in SQLite (WAL) with Go and Python Tree-sitter parsers.

## 2. Scope & Boundaries
- **In Scope**:
  - Go module initialization (`go.mod`) and CLI skeleton (`cmd/svcs/main.go`).
  - SQLite WAL `Store` (`internal/store`) for `Symbol`, `Content Hash`, `Dependency Edge`, and `ChangeSet` records.
  - `go-tree-sitter` adapters (`internal/parser`) for **Go** and **Python** extracting `Symbol`s, `Signature`s, and `calls` / `implements` / `verifies` / `contains` edges.
  - Deterministic `Symbol ID` preservation across formatting and file moves.
  - `graph.query(symbol_id, depth)` traversal (`internal/graph`).
- **Out of Scope**:
  - Parallel `Intent Namespace`s and `merge.simulate` (covered in `feat-02`).
  - `Verification Proof` sandbox execution (covered in `feat-03`).
  - MCP transport and Python external plugins (covered in `feat-04`).

## 3. High-Level Approach
Parse Go and Python source files via `go-tree-sitter`, normalize AST subtrees into SHA-256 `Content Hash`es, assign stable `Symbol ID`s, and persist nodes and typed `Dependency Edge`s in SQLite WAL tables. Expose subgraph traversal up to `depth` hops.

## 4. Dependencies & Prerequisites
- Go 1.23+, C compiler toolchain for `go-tree-sitter`, SQLite driver.

## 5. Architectural Decision Records (ADRs)
- [ADR 0001: Go Core with go-tree-sitter and SQLite (WAL) Storage](../../project/ADRs/0001-go-treesitter-sqlite-core.md)
- [ADR 0002: Go + Python MVP Adapters and Python-Friendly Plugin Protocol](../../project/ADRs/0002-python-plugin-protocol-and-mvp-adapters.md)
