# Task List: Sync embedded svcs-hook.js template and SDD project docs — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | fix | Sync embedded svcs-hook.js asset with .agents/scripts/svcs-hook.js | `internal/bridge/assets/svcs-hook.js` | None | Copy-Item + svcs-dev.ps1 -Task test |
| [x] | TASK-02 | docs | Update ARCHITECTURE.md, ROADMAP.md, and STATE.md to reflect feat-00..feat-33 | `.specs/codebase/ARCHITECTURE.md`, `.specs/project/ROADMAP.md`, `.specs/project/STATE.md` | TASK-01 | verify-sdd-integrity.js + check-spec-drift.js |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
