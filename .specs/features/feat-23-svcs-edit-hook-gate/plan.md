# Implementation Plan: PreToolUse Edit Gate for SVCS Supported Languages (`feat-23-svcs-edit-hook-gate`)

## 1. Problem Statement & Motivation
Currently, `.agents/hooks.json` only wires `PreToolUse` for `run_command` (`git commit`). Agents can still call `edit_file` or `write_file` directly on Go/Python/Rust/TS source files without consulting `graph_query` or opening an `Intent Namespace` via `namespace_fork`.

## 2. Proposed Solution
1. Extend `handlePreToolUse` in `.agents/scripts/svcs-hook.js` (and `internal/bridge/assets/svcs-hook.js`) to inspect `edit_file` and `write_file` calls:
   - Check if `args.Path` / `args.path` has one of the 14 SVCS-supported code extensions (and `.svcs/svcs.db` exists).
   - If no `Intent Namespace` is open in `.svcs/namespaces.db`, return `{"decision": "deny", "reason": "..."}` instructing the agent to use `graph_query` and `namespace_fork` / `symbol_patch` first.
   - Non-code files (`.md`, `.json`, `.html`, etc.) and edits when an `Intent Namespace` is already open are allowed.
2. Register `edit_file` and `write_file` matchers under `svcs-namespace-commit-gate` (or `svcs-edit-gate`) in `.agents/hooks.json` and `internal/bridge/hooks.go`.
3. Add unit tests in `.agents/scripts/svcs-hook.test.js` and rebuild `.svcs/bin/svcs.exe`.

## 3. Scope & File Boundaries
- `.agents/scripts/svcs-hook.js`
- `.agents/scripts/svcs-hook.test.js`
- `.agents/hooks.json`
- `internal/bridge/assets/svcs-hook.js`
- `internal/bridge/hooks.go`
- `.specs/project/STATE.md`
