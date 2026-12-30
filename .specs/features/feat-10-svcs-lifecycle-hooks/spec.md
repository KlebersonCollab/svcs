# Specification: SVCS Lifecycle Hooks Gate (`feat-10-svcs-lifecycle-hooks`)

## Acceptance Criteria (BDD)

### AC-1: Imperative SessionStart SVCS Context Injection
- **Given** a repository with `.svcs/svcs.db` initialized
- **When** `svcs-hook.js session-start` executes
- **Then** it outputs valid JSON containing `injectSteps[0].systemMessage.systemMessage`
- **And** the message imperatively directs the agent to use `graph_query`, `history_why`, `namespace_fork`, `symbol_patch`, `merge_simulate`, `namespace_verify`, and `namespace_commit`
- **And** includes the current `svcs sync` status (`HEAD` vs `last_synced_sha`).
- **Sensor**: `node --test .agents/scripts/svcs-hook.test.js`

### AC-2: PreToolUse Gate Against Uncommitted Intent Namespaces
- **Given** a `run_command` payload whose `CommandLine` invokes `git commit`
- **When** `.svcs/namespaces.db` has one or more active `Intent Namespace`s
- **Then** `svcs-hook.js pre-tool-use` returns `{"decision": "deny", "reason": "..."}` instructing the agent to verify/commit or close the open namespace first
- **And** when no active namespaces exist or the command is not `git commit`, it returns `{"decision": "allow"}`.
- **Sensor**: `node --test .agents/scripts/svcs-hook.test.js`

### AC-3: Stop Gate Enforcing `svcs sync` With Anti-Loop Guardrail
- **Given** a clean git working tree where `HEAD` differs from `last_synced_sha` in `.svcs/bridge_state.json`
- **When** `svcs-hook.js stop` executes with `terminationReason === "NO_TOOL_CALL"` and `executionNum <= 1`
- **Then** it returns `{"decision": "continue", "reason": "..."}` instructing the agent to run `.\.svcs\bin\svcs.exe sync`
- **And** when `executionNum > 1` or `HEAD === last_synced_sha` or the working tree is dirty, it returns `{"decision": "allow"}`.
- **Sensor**: `node --test .agents/scripts/svcs-hook.test.js`

### AC-4: `.agents/hooks.json` Wiring & SDD Integrity
- **Given** `.agents/hooks.json`
- **When** validated and executed
- **Then** `SessionStart`, `PreToolUse`, and `Stop` invoke `node scripts/svcs-hook.js <event>`
- **And** `node .agents/scripts/verify-sdd-integrity.js` passes.
- **Sensor**: `node .agents/scripts/verify-sdd-integrity.js` and `node .agents/scripts/check-spec-drift.js --working-tree`
