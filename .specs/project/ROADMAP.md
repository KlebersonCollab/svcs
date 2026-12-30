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

## Milestone M6: Polyglot Adapters, Cockpit UI & Hooks (`feat-06`–`feat-27`) — [x]
- [x] `.gitignore` support (`feat-06`), SVCS Cockpit UI + Visual AST Graph (`feat-07`, `feat-22`), and 13 Tree-sitter AST adapters (`feat-12`, `feat-14`, `feat-19`, `feat-20`).
- [x] Full 11-tool MCP lifecycle (`feat-08`, `feat-09`, `feat-17`) and Antigravity `SessionStart` / `PreToolUse` / `Stop` hooks (`feat-10`, `feat-11`, `feat-23`, `feat-27`).
- [x] Bridge safety, stale-file pruning, and Windows CGO build/test script (`feat-15`, `feat-16`, `feat-18`, `feat-21`, `feat-24`, `feat-25`, `feat-26`).

## Milestone M7: CI, CLI Parity & Git History Backfill (`feat-28`–`feat-33`) — [x]
- [x] Go `type_declaration` sync fix, Go SDD review support, and GitHub Actions CGO/Node/Python CI (`feat-28`, `feat-29`, `feat-30`).
- [x] Missing CLI subcommands (`status`, `query`, `verify`) and Git commit history backfill for `history_why` (`feat-31`, `feat-32`).
- [x] Embedded `svcs-hook.js` template sync and SDD documentation alignment (`feat-33`).

## Milestone M8: AI-Core Evolution (`feat-35`–`feat-38`)
- [x] Phase A (`feat-35`): `symbol_add` MCP tool, tombstone-aware sandbox materialization + hardlinks, compile-first 0-test verification, strict `overlay_hash` proof binding, indexed `changeset_symbols`.
- [x] Phase B (`feat-36`): Token-budgeted `graph_query`, `graph_search` (FTS5), `impact_analyze`, and Programmatic Tool Calling (`svcs_exec`).
- [x] Phase C (`feat-37`): `merge_apply`, base-drift + `namespace_rebase`, `symbol_revert`, and advisory symbol leases.
- [x] Phase D (`feat-38`): Executable architectural invariants (`.svcs/invariants.json`), `implements`/`imports` edges, and containerized sandbox.

## Future (v0.2+)
- Remote SVCS object sync & team shared graph cache.
