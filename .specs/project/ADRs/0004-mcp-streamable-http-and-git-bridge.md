# ADR 0004: Modern MCP Transport (stdio + Streamable HTTP) and Git Compatibility Bridge

## Status
Accepted

## Context
AI agents and IDEs connect to SVCS via MCP, and engineering teams host code on GitHub/GitLab/Azure DevOps. Legacy MCP HTTP+SSE transport (2024-11-05) has been superseded by **Streamable HTTP** (MCP 2025-03-26 spec).

## Decision
1. **MCP Transport**: Implement the native `MCP Daemon` (`internal/mcp`) supporting **`stdio`** (for local CLI/editor spawning) and **`Streamable HTTP`** (single `/mcp` endpoint with JSON-RPC POST + optional SSE streaming per the latest MCP spec, NOT legacy dual-endpoint SSE).
2. **Git Compatibility Bridge**: Implement `svcs init` (ingests an existing Git repo into `.svcs/svcs.db`) and `svcs sync` (projects verified SVCS `ChangeSet`s to clean Git commits with formatted `Semantic Diff` and `Verification Proof` in the commit/PR body).

## Consequences
- **Positive**: Full compatibility with modern MCP clients (Claude Code, Cursor, NextEditor, Antigravity) and zero-friction adoption on existing Git remotes.
- **Negative / Trade-offs**: Must verify exact `Streamable HTTP` session/header compliance against the official MCP specification during `feat-04` implementation.
