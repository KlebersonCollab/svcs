# SVCS Product Roadmap

## Milestone M0: Foundation & SDD Alignment (Current)
- [x] Phase 0 Grilling Session & architectural alignment (Go + Python MVP, SQLite WAL, Streamable HTTP MCP, Ephemeral Workspace).
- [x] Canonical SDD project docs, ADRs, and MVP feature specifications (`feat-01` through `feat-05`).

## Milestone M1: Core AST Graph & Storage (`feat-01-ast-graph-store`) — [x]
- [x] Go core binary scaffolding (`cmd/svcs`, `internal/store`, `internal/graph`, `internal/parser`).
- [x] SQLite (WAL) content-addressed store for `Symbol`s, `Content Hash`es, `Dependency Edge`s, and `ChangeSet`s.
- [x] Tree-sitter parsers (`go-tree-sitter`) for **Go** and **Python** with stable `Symbol ID` tracking and `calls` / `implements` / `verifies` edge extraction.

## Milestone M2: CoW Namespaces & Semantic Merge (`feat-02-cow-namespaces-merge`) — [x]
- [x] Ephemeral `Intent Namespace` lifecycle (`fork`, `list`, `discard`) via CoW overlay tables.
- [x] Optimistic Contract Locking (same-file, disjoint-symbol parallel edits).
- [x] `merge.simulate` engine detecting `Contract Conflict`s and `Symbol` body collisions before commit.

## Milestone M3: Structured ChangeSets & Verification Sandbox (`feat-03-changeset-verification`) — [x]
- [x] 3-block `ChangeSet` model (`Intent / Constraint`, `Semantic Diff`, `Verification Proof`).
- [x] `Ephemeral Workspace` materializer (hardlinked unchanged files + patched symbol files).
- [x] Subgraph-scoped test runner (`verifies` traversal) generating deterministic `Verification Proof` digests.

## Milestone M4: Native MCP Daemon & Python Plugin Protocol (`feat-04-mcp-daemon-and-plugins`) — [x]
- [x] MCP server supporting `stdio` and `Streamable HTTP` (2025-03-26 spec).
- [x] Core MCP tools: `graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, `history.why`.
- [x] JSON-RPC stdio `Plugin` host enabling Python-authored language/analyzer plugins.

## Milestone M5: Git Compatibility Bridge & Open-Core v0.1 (`feat-05-git-compatibility-bridge`) — [x]
- [x] `svcs init`: ingest existing Git repository (`HEAD` + history/branches) into the `AST Graph`.
- [x] `svcs sync`: project verified SVCS `ChangeSet`s into clean Git commits with formatted `Semantic Diff` + `Verification Proof` PR/commit bodies.
- [x] End-to-end multi-agent dogfooding benchmark (parallel agents editing Go + Python repo).

## Future (v0.2+)
- Additional Tree-sitter adapters (TypeScript/JS, Rust, Java).
- Containerized verification sandboxes (Docker/Podman).
- Remote SVCS object sync & team shared graph cache.
