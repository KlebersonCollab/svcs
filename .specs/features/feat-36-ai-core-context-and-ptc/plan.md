# Plan: AI-Core Context Views, FTS5 Search, Impact Analysis, and Programmatic Tool Calling

## 1. Problem Statement & Motivation
1. `graph_query` always returns the full `Body` of every symbol in the subgraph with no direction filter, edge filter, or token budget, flooding LLM context windows on non-trivial repositories.
2. Agents lack a semantic/keyword search tool (`graph_search`) over symbols and `ChangeSet` intents, and lack a pre-edit blast-radius tool (`impact_analyze`).
3. Multi-step agent workflows (query → filter → fork → patch → verify → commit) require N sequential MCP round-trips, inflating latency and context. Adopting Anthropic's **Programmatic Tool Calling (PTC)** via a sandboxed `svcs_exec` runtime lets agents compose `svcs.*` calls in JavaScript in one turn, returning only the final aggregated output.

## 2. Scope & Boundaries
- **In Scope**:
  - `graph.QueryWithOptions` (`view`: `full`|`skeleton`|`hybrid`, `direction`: `both`|`incoming`|`outgoing`, `edge_kinds`, `max_tokens`) and wiring into `graph_query` MCP tool.
  - SQLite FTS5 (`symbols_fts`, `changesets_fts`) in `internal/store/sqlite.go` + `SearchGraph` + `graph_search` MCP tool.
  - `graph.AnalyzeImpact` (`internal/graph/impact.go`) + `impact_analyze` MCP tool (callers, affected tests, competing open namespaces).
  - Sandboxed `svcs_exec` MCP tool (`internal/mcp/ptc.go`) powered by `github.com/dop251/goja` with `svcs.*` bindings, `console.log` capture, and strict timeout/interrupt enforcement.
- **Out of Scope**:
  - `merge_apply`, `namespace_rebase`, `symbol_revert` (Phase C), and `.svcs/invariants.json` / container sandbox (Phase D).

## 3. High-Level Approach
- Keep `graph.Query` backward-compatible by delegating to `QueryWithOptions`.
- Use SQLite `fts5` virtual tables maintained on `UpsertSymbol`, `DeleteSymbol`, and `SaveChangeSet`, with automatic backfill in `OpenSQLite`.
- Expose `svcs.*` functions inside a fresh `goja.Runtime` per `svcs_exec` call, invoking `s.callTool` internally with a `time.AfterFunc` calling `vm.Interrupt("execution timeout")`.

## 4. Dependencies & Prerequisites
- `feat-35-core-trust-and-symbol-add` complete.
- `github.com/dop251/goja` pure-Go dependency.

## 5. Architectural Decision Records (ADRs)
- Uses pure-Go `goja` for `svcs_exec` PTC to preserve single-binary distribution without embedding Node.js or Python for MCP script orchestration.
