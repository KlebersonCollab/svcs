# ADR 0001: Go Core with go-tree-sitter and SQLite (WAL) Storage

## Status
Accepted

## Context
SVCS requires a fast, single-binary local engine capable of incremental multi-language AST parsing, content-addressed graph storage, and concurrent Copy-on-Write (CoW) namespace queries for 10+ parallel coding agents.

## Decision
1. **Core Language**: **Go** (`go1.23+`) for rapid development, strong concurrency primitives (goroutines/channels), and native MCP/HTTP ergonomics.
2. **AST Parsing**: **`go-tree-sitter`** (CGO bindings to `tree-sitter`) for incremental syntax parsing without requiring heavyweight language compilers.
3. **Local Storage**: **SQLite in WAL (Write-Ahead Logging) mode** (`modernc.org/sqlite` or `mattn/go-sqlite3`) as the single-file, ACID-compliant content-addressed store for `Symbol`s, `Dependency Edge`s, `Intent Namespace` overlays, and `ChangeSet`s.

## Consequences
- **Positive**: Single-file repository state (`.svcs/svcs.db`), zero external database daemon, concurrent read/write via SQLite WAL, fast Go iteration.
- **Negative / Trade-offs**: `go-tree-sitter` introduces CGO build dependencies (mitigated via documented build toolchain / `CGO_ENABLED=1` CI); SQLite single-writer lock requires batching writes inside short transactions.
- **Reversibility**: Storage layer is hidden behind a Go `Store` interface (`internal/store`), allowing migration to RocksDB/BadgerDB in v0.2+ if write throughput demands it.
