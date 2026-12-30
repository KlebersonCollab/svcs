# Implementation Plan: MCP Tool Names Compatibility (Underscore) (`feat-09-mcp-tool-names-underscore`)

## 1. Problem Statement & Motivation
When connecting `svcs serve` as an MCP server inside Antigravity / NextEditor (and other Gemini/Claude/OpenAI MCP hosts), the client rejects all 7 SVCS tools during `tools/list` ingestion because their names contain dots (`.`):
```text
encountered invalid tool graph.query: tool name mcp_svcs_graph.query violates ^[a-zA-Z0-9_-]{1,64}$
```
As a result, the `svcs` MCP server connects but exposes `0` tools to the AI agent.

## 2. Proposed Solution
1. Change canonical tool names advertised by `defaultTools()` in `internal/mcp/tools.go` from dot-separated (`graph.query`) to underscore-separated (`graph_query`, `namespace_fork`, `symbol_patch`, `merge_simulate`, `history_why`, `namespace_verify`, `namespace_commit`), strictly conforming to `^[a-zA-Z0-9_-]{1,64}$`.
2. Normalize incoming tool names in `Server.callTool()` (`strings.ReplaceAll(name, ".", "_")`) so legacy dot-separated names (`graph.query`, etc.) continue to work as backward-compatible aliases.
3. Update Cockpit UI `defaultMCPTools` in `internal/ui/server.go`, update `AGENTS.override.md` MCP workflow instructions, update `tools/list` expectation in `internal/mcp/server_test.go`, and add regression tests for regex compliance and dual-name invocation.
4. Rebuild `.svcs/bin/svcs.exe` and verify end-to-end over stdio.

## 3. Scope & File Boundaries
- `internal/mcp/tools.go`
- `internal/mcp/server_test.go`
- `internal/ui/server.go`
- `AGENTS.override.md`
- `.specs/project/STATE.md`
