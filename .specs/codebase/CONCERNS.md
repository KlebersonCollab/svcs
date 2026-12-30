# Technical Concerns & Risks

1. **CGO Cross-Compilation (`go-tree-sitter`)**: Building single binaries across Windows/Linux/macOS requires C toolchain setup (`zig cc` or platform C compilers in CI).
2. **Symbol ID Stability Across Renames/Moves**: Heuristic matching (signature + normalized AST hash + structural similarity) must handle renamed functions without losing `history.why` lineage.
3. **SQLite Write Contention**: Under 10+ concurrent agent namespaces, SQLite WAL requires short write transactions and `busy_timeout` tuning to avoid `SQLITE_BUSY`.
4. **MCP Streamable HTTP Compliance**: Must track the latest MCP `2025-03-26` Streamable HTTP transport spec (session IDs, `Accept` headers, POST/GET/DELETE semantics) rather than legacy SSE.
5. **Windows Hardlink & Path Limits**: `Ephemeral Workspace` materializer must gracefully fall back to file copy if hardlinks fail across volumes on Windows.
