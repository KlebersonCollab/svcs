# Specification: PreToolUse Edit Gate for SVCS Supported Languages (`feat-23-svcs-edit-hook-gate`)

## Acceptance Criteria (BDD)

### AC-1: `edit_file`/`write_file` on Supported Code Requires Active Intent Namespace
- **Given** a repository with `.svcs/svcs.db` and 0 open `Intent Namespace`s
- **When** `PreToolUse` receives `edit_file` or `write_file` for a supported code file (e.g., `internal/mcp/tools.go` or `app.py`)
- **Then** `svcs-hook.js pre-tool-use` returns `{"decision": "deny", "reason": "..."}` directing the agent to `graph_query` and `namespace_fork` / `symbol_patch`.
- **Sensor**: `node --test .agents/scripts/svcs-hook.test.js`

### AC-2: Non-Code Files & Active-Namespace Edits Are Allowed
- **Given** a repository with `.svcs/svcs.db`
- **When** `PreToolUse` receives `edit_file` for a non-code file (e.g., `README.md`, `tasks.md`, `hooks.json`) OR for a `.go` file when an `Intent Namespace` is open
- **Then** `svcs-hook.js pre-tool-use` returns `{"decision": "allow"}`.
- **Sensor**: `node --test .agents/scripts/svcs-hook.test.js`
