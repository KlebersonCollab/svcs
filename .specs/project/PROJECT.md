# SVCS — Semantic Version Control System (Git AI-Core)

## 1. Vision & North Star
SVCS is a **Semantic Version Control System** designed as an AI-native core for multi-agent software engineering. Traditional Git (designed in 2005 for human-readable line diffs) becomes a structural bottleneck when a fleet of autonomous coding agents operates concurrently on the same repository: line-based merges generate false formatting/move conflicts, fail to detect broken cross-file contracts, and waste LLM context windows on raw file dumps.

SVCS replaces opaque text blobs with a **content-addressed Abstract Syntax Tree (AST) Graph**, ephemeral **Copy-on-Write (CoW) Intent Namespaces**, **Contract Conflict Detection**, and **Spec + Verification Proof ChangeSets**, exposed natively over **MCP (Model Context Protocol)** while maintaining bidirectional compatibility with standard Git remotes.

## 2. Core Objectives
1. **Symbol-Level Atomicity**: Track logical code symbols (functions, structs, classes, interfaces, endpoints, tests) with stable `Symbol ID`s resilient to file moves and formatting.
2. **Zero-Friction Parallelism**: Allow 10+ concurrent agents to work in isolated `Intent Namespace`s via in-memory/SQLite CoW pointers without disk-heavy worktree thrashing.
3. **Semantic Contract Safety**: Detect and block contract divergences (e.g., signature changes vs. stale call sites) before merge via `merge.simulate`.
4. **Traceable Spec + Proof History**: Bind every `ChangeSet` to its `Intent / Constraint`, `Semantic Diff`, and `Verification Proof`.
5. **AI-Native Protocol + Extensibility**: Expose `graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, and `history.why` over MCP (`stdio` and `Streamable HTTP`), with a Python-friendly external plugin protocol.
6. **Real-World Adoption**: Provide a `Git Compatibility Bridge` (`svcs init`, `svcs sync`) so teams keep GitHub/GitLab/Azure DevOps workflows intact.

## 3. Target Audience
- Multi-agent AI IDEs (e.g., NextEditor / Antigravity / Cursor / Claude Code orchestrators).
- Engineering teams running parallel autonomous coding agents on shared repositories.
- Open-Core developer tools ecosystem (local Go binary + Python plugin ecosystem).

## 4. Non-Goals (MVP)
- Replacing GitHub/GitLab remote hosting infrastructure in v0.1.
- Full compiler/type-checker replacement for every language (MVP uses Tree-sitter AST + signature/contract extraction + delegated test runners).
- Distributed multi-node consensus server (MVP is local-first single binary + SQLite WAL).
