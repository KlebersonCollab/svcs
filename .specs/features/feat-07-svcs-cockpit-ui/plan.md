# Plan: SVCS Cockpit Web UI & Config (`feat-07-svcs-cockpit-ui`)

## 1. Problem Statement & Motivation
Because SVCS is a ground-up AI-native VCS (`AST Graph`, `Intent Namespace`s, `ChangeSet`s with `Verification Proof`, and `MCP Daemon`), operators need a built-in visual interface to inspect graph traceability, active namespaces, MCP daemon status, and repository configuration without querying SQLite manually.

## 2. Scope & Boundaries
- **In Scope**:
  - Embedded single-page web UI (`//go:embed`) served by `internal/ui`.
  - JSON endpoints: `/api/status` (graph/MCP/bridge counts), `/api/graph` (symbols & edges), `/api/namespaces` (active CoW namespaces), `/api/changesets` (Intent + Semantic Diff + Verification Proof timeline), `/api/config` (`GET`/`POST` `.svcs/config.json`).
  - `svcs ui [--addr 127.0.0.1:7432] [--data-dir .svcs] [--no-open]` CLI command that starts the Cockpit server (and optionally opens the default browser).
- **Out of Scope**:
  - Multi-user authentication or remote hosting (binds `127.0.0.1` by default).

## 3. High-Level Approach
Embed a zero-dependency HTML/CSS/JS Cockpit in `internal/ui/static/index.html` using Go's `embed` package, backed by a lightweight `http.Handler` reading SQLite (`svcs.db` / `namespaces.db`), `bridge_state.json`, and `.svcs/config.json`.

## 4. Dependencies & Prerequisites
- `feat-01` through `feat-06`.

## 5. Architectural Decision Records (ADRs)
- [ADR 0001: Go Core with go-tree-sitter and SQLite (WAL) Storage](../../project/ADRs/0001-go-treesitter-sqlite-core.md)
- [ADR 0004: Modern MCP Transport (stdio + Streamable HTTP) and Git Compatibility Bridge](../../project/ADRs/0004-mcp-streamable-http-and-git-bridge.md)
