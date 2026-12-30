# Plan: MCP Daemon & Python Plugin Protocol (`feat-04-mcp-daemon-and-plugins`)

## 1. Problem Statement & Motivation
AI agents should not parse brittle CLI stdout with regex. SVCS needs a native `MCP Daemon` exposing semantic primitives (`graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, `history.why`) over `stdio` and modern `Streamable HTTP`, plus an external JSON-RPC `Plugin` protocol so developers can extend SVCS in Python.

## 2. Scope & Boundaries
- **In Scope**:
  - MCP Server (`internal/mcp`) supporting `stdio` and `Streamable HTTP` (MCP `2025-03-26` spec, NOT legacy HTTP+SSE).
  - 5 core MCP tools: `graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, `history.why`.
  - JSON-RPC 2.0 stdio `Plugin` host (`internal/plugin`) + Python reference SDK (`plugins/python-sdk/`).
- **Out of Scope**:
  - Remote multi-tenant authentication/OAuth (local daemon binds `127.0.0.1` by default).

## 3. High-Level Approach
Implement a stateless MCP JSON-RPC dispatcher mapped to `internal/graph`, `internal/namespace`, `internal/merge`, and `internal/sandbox`. Serve over `os.Stdin`/`os.Stdout` or a single `/mcp` `Streamable HTTP` endpoint. Manage long-lived Python plugin subprocesses via JSON-RPC over stdio pipes.

## 4. Dependencies & Prerequisites
- `feat-01`, `feat-02`, `feat-03`.
- Verify exact `Streamable HTTP` MCP specification headers/session lifecycle before implementing `TASK-03`.

## 5. Architectural Decision Records (ADRs)
- [ADR 0002: Go + Python MVP Adapters and Python-Friendly Plugin Protocol](../../project/ADRs/0002-python-plugin-protocol-and-mvp-adapters.md)
- [ADR 0004: Modern MCP Transport (stdio + Streamable HTTP) and Git Compatibility Bridge](../../project/ADRs/0004-mcp-streamable-http-and-git-bridge.md)
