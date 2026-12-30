# Specification: AI-Core Context Views, FTS5 Search, Impact Analysis, and Programmatic Tool Calling

## 1. User Stories
- **US-1**: As an AI coding agent, I want `graph_query` to support `view` (`full`, `skeleton`, `hybrid`), `direction`, `edge_kinds`, and `max_tokens` so that I can inspect architecture without overflowing my context window.
- **US-2**: As an AI coding agent, I want `graph_search` backed by SQLite FTS5 so that I can find symbols and historical `ChangeSet` intents by keyword.
- **US-3**: As an AI coding agent, I want `impact_analyze` so that I can see affected callers, mapped tests, and competing open namespaces before modifying a symbol.
- **US-4**: As an AI coding agent, I want `svcs_exec` (Programmatic Tool Calling) so that I can execute loops, filtering, and multi-step `svcs.*` tool pipelines in a single MCP call.

## 2. Business Rules & Invariants
- **BR-1 (`graph_query` Views & Budget)**: `view: "skeleton"` MUST clear `Body` on all returned symbols; `view: "hybrid"` MUST preserve `Body` on `RootIDs` and clear `Body` on non-root neighbors. When `max_tokens > 0`, `QueryWithOptions` MUST bound approximate output tokens (`chars/4`) and set `Truncated: true` and `OmittedSymbols` when symbols are omitted.
- **BR-2 (FTS5 `graph_search`)**: `SQLiteStore` MUST maintain `symbols_fts` and `changesets_fts` FTS5 tables on writes and backfill existing rows on `OpenSQLite`. `graph_search` MUST support `scope` (`all`, `symbols`, `changesets`) and `limit`.
- **BR-3 (`impact_analyze`)**: `impact_analyze` MUST accept `symbol` or `intent_id` and return `target_symbols`, `direct_callers`, `transitive_callers`, `affected_tests`, and `competing_namespaces`.
- **BR-4 (`svcs_exec` PTC Sandbox)**: `svcs_exec` MUST run each script in a fresh isolated `goja` VM with `svcs.*` bindings (exposing all non-recursive SVCS tools), block `svcs_exec` self-recursion, enforce `timeout_seconds` (default `10`, max `60`) via `vm.Interrupt`, and return `{result, logs, tool_calls}`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: `graph_query` skeleton/hybrid and token budget**
  - **Given** a multi-hop call graph in SQLite
  - **When** an agent calls `graph_query` with `view: "hybrid"` and `max_tokens: 300`
  - **Then** root symbols retain `Body`, neighbor symbols have empty `Body`, and total output respects the token budget with `truncated` / `omitted_symbols` metadata when exceeded.
- **AC-2: `graph_search` FTS5 finds symbols and intents**
  - **Given** indexed symbols and committed `ChangeSet`s
  - **When** an agent calls `graph_search` with `query: "tax"`
  - **Then** matching symbols and `ChangeSet` intents are returned ranked by relevance.
- **AC-3: `impact_analyze` reports callers, tests, and competing namespaces**
  - **Given** `TestA` -> `CallerA` -> `TargetB` and two open namespaces touching `TargetB`
  - **When** an agent calls `impact_analyze` for `TargetB`
  - **Then** `direct_callers`, `affected_tests`, and `competing_namespaces` are returned accurately.
- **AC-4: `svcs_exec` runs multi-step PTC pipeline in one call**
  - **Given** an indexed repository
  - **When** an agent calls `svcs_exec` with a JS script calling `svcs.graph_search` and `svcs.graph_query` in a loop and returning a filtered summary
  - **Then** `svcs_exec` returns `{result, logs, tool_calls}` without leaking intermediate payloads.

### Input & Validation Scenarios
- **AC-5: Invalid `view`, `direction`, empty `query`, or missing `code`**
  - **Given** invalid `view: "unknown"`, empty `graph_search.query`, or empty `svcs_exec.code`
  - **When** the tool is invoked
  - **Then** the server returns `ErrCodeInvalidParams` (`-32602`).

### Edge Cases & Exceptions (Resilience)
- **AC-6: `svcs_exec` infinite loop timeout**
  - **Given** a script `while (true) {}` with `timeout_seconds: 1`
  - **When** `svcs_exec` executes
  - **Then** `vm.Interrupt` aborts execution within ~1s and returns a tool error without hanging the MCP server.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `view` | `"full"`, `"skeleton"`, `"hybrid"` | `"invalid"`, `""` |
| `direction` | `"both"`, `"incoming"`, `"outgoing"` | `"sideways"` |
| `max_tokens` | `0`, `200`, `4000` | `-1` |
| `svcs_exec.code` | `"return svcs.namespace_list().length;"` | `""`, `"while(true){}"`, `"svcs.svcs_exec({})"` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Go Tests | `.\scripts\svcs-dev.ps1 -Task test` | 100% pass across all Go packages |
| Go Vet | `go vet ./...` | 0 errors |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | 100% pass |
