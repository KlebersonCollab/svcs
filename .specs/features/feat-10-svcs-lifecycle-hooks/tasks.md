# Task List: SVCS Lifecycle Hooks Gate (`feat-10-svcs-lifecycle-hooks`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write unit tests for `session-start`, `pre-tool-use`, and `stop` handlers (AC-1, AC-2, AC-3) | `.agents/scripts/svcs-hook.test.js` | None | Created `.agents/scripts/svcs-hook.test.js` (6/6 tests PASS) |
| [x] | TASK-02 | feat | Implement `.agents/scripts/svcs-hook.js` with `SessionStart`, `PreToolUse`, and `Stop` handlers | `.agents/scripts/svcs-hook.js` | TASK-01 | Created `.agents/scripts/svcs-hook.js`; `node --test` 6/6 PASS |
| [x] | TASK-03 | feat | Register `svcs-hook.js` in `.agents/hooks.json` for `SessionStart`, `PreToolUse`, and `Stop` | `.agents/hooks.json` | TASK-02 | Updated `.agents/hooks.json` with `svcs-workflow-gate`, `svcs-namespace-commit-gate`, `svcs-sync-stop-gate` |
| [x] | TASK-04 | review | Run `node --test`, SDD integrity & drift sensors, and update `.specs/project/STATE.md` | `.specs/project/STATE.md`, `.agents/hooks.json`, `.agents/scripts/svcs-hook.js` | TASK-03 | `node --test` (6/6 PASS), `verify-sdd-integrity.js` OK, `check-spec-drift.js` OK |
