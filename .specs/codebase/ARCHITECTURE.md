# System Architecture (Target Blueprint)

## High-Level Layers
1. **CLI & Daemon Entry (`cmd/svcs`)**: Command router (`init`, `sync`, `serve`, `status`, `query`, `verify`).
2. **AST Parser & Symbolizer (`internal/parser`)**: Incremental `go-tree-sitter` parser for Go and Python, assigning deterministic `Symbol ID`s and normalizing AST subtrees into `Content Hash`es.
3. **Content-Addressed Graph Store (`internal/store`, `internal/graph`)**: SQLite WAL persistence for `Symbol`s, `Dependency Edge`s (`calls`, `implements`, `verifies`, `contains`), and `ChangeSet`s.
4. **CoW Namespace & Merge Engine (`internal/namespace`, `internal/merge`)**: Copy-on-Write `Intent Namespace` overlays, Optimistic Contract Locking, and `merge.simulate` conflict detector.
5. **Verification Sandbox (`internal/sandbox`)**: `Ephemeral Workspace` materializer and subgraph-scoped test runner producing `Verification Proof`s.
6. **MCP Server & Plugin Host (`internal/mcp`, `internal/plugin`)**: `stdio` + `Streamable HTTP` MCP server and JSON-RPC subprocess host for Python plugins.
7. **Git Compatibility Bridge (`internal/bridge`)**: Bidirectional projection between `.git` commits/worktree and SVCS `ChangeSet`s.
