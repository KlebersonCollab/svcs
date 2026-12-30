# Implementation Plan: SVCS Lifecycle Hooks Gate (`feat-10-svcs-lifecycle-hooks`)

## 1. Problem Statement & Motivation
Relying solely on `AGENTS.override.md` instructions for SVCS MCP usage is advisory rather than imperative. Following the repository's `antigravity-lifecycle-hooks` pattern (`.agents/hooks.json`), SVCS needs native lifecycle hooks so every Antigravity session automatically receives imperative SVCS MCP context at `SessionStart`, guards `git commit` when open `Intent Namespace`s exist in `PreToolUse`, and enforces `svcs sync` when `HEAD` is ahead of `.svcs/bridge_state.json` at `Stop`.

## 2. Proposed Solution
1. Create `.agents/scripts/svcs-hook.js` (zero external npm dependencies, pure JSON stdio protocol matching `sdd-hook.js`) supporting:
   - `session-start`: Detects `.svcs/svcs.db`, reads `.svcs/bridge_state.json` (`last_synced_sha`) vs `HEAD`, and injects an imperative `systemMessage` mandating `graph_query`, `history_why`, `namespace_fork`, `symbol_patch`, `merge_simulate`, `namespace_verify`, and `namespace_commit` for Go/Python symbol work.
   - `pre-tool-use`: Inspects `run_command` calls for `git commit`; if `.svcs/namespaces.db` contains open `Intent Namespace`s (`status = 'active'`), denies with a clear remediation message (`namespace_verify` + `namespace_commit` or discard).
   - `stop`: With single-turn anti-loop guardrail (`executionNum <= 1`, `terminationReason === 'NO_TOOL_CALL'`), checks if `HEAD` differs from `last_synced_sha` while the working tree is clean, returning `decision: "continue"` so the agent runs `.\.svcs\bin\svcs.exe sync`.
2. Register `svcs-workflow-gate`, `svcs-namespace-commit-gate`, and `svcs-sync-stop-gate` in `.agents/hooks.json`.
3. Add comprehensive unit tests in `.agents/scripts/svcs-hook.test.js` runnable via `node --test`.

## 3. Scope & File Boundaries
- `.agents/scripts/svcs-hook.js`
- `.agents/scripts/svcs-hook.test.js`
- `.agents/hooks.json`
- `.specs/project/STATE.md`
