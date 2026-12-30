# Task List: PreToolUse Edit Gate for SVCS Supported Languages (`feat-23-svcs-edit-hook-gate`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add `edit_file`/`write_file` PreToolUse gate unit tests in `.agents/scripts/svcs-hook.test.js` | `.agents/scripts/svcs-hook.test.js` | None | `node --test` (7/7 PASS) |
| [x] | TASK-02 | feat | Implement supported-language `edit_file`/`write_file` gate in `.agents/scripts/svcs-hook.js` and sync to `internal/bridge/assets/svcs-hook.js` | `.agents/scripts/svcs-hook.js`, `internal/bridge/assets/svcs-hook.js` | TASK-01 | Implemented `SUPPORTED_CODE_EXTS` gate + synced asset |
| [x] | TASK-03 | feat | Register `edit_file` and `write_file` PreToolUse matchers in `.agents/hooks.json` and `internal/bridge/hooks.go` | `.agents/hooks.json`, `internal/bridge/hooks.go` | TASK-02 | Updated `.agents/hooks.json` & `hooks.go` |
| [x] | TASK-04 | review | Rebuild `.svcs/bin/svcs.exe`, run Node + Go + SDD verification sensors, commit, and sync | `.specs/project/STATE.md`, `internal/bridge/hooks.go` | TASK-03 | `go vet ./...`, `internal/bridge` PASS, `node --test` (7/7 PASS), `verify-sdd-integrity.js` OK |
