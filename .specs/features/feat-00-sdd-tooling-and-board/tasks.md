# Task List: SDD Tooling & NextEditor Board Plugin (`feat-00-sdd-tooling-and-board`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | review | Register SDD integrity, drift, and scaffolding scripts | `.agents/scripts/auto-discover.js`, `.agents/scripts/check-spec-drift.js`, `.agents/scripts/compact-memory.js`, `.agents/scripts/create-feature.js`, `.agents/scripts/export-docs.js`, `.agents/scripts/generate-drift-report.js` | None | `verify-sdd-integrity.js` OK |
| [x] | TASK-02 | review | Register SDD review, hook, and dashboard scripts | `.agents/scripts/install-hooks.js`, `.agents/scripts/run-sdd-review.js`, `.agents/scripts/run-spec-review.js`, `.agents/scripts/sdd-hook.js`, `.agents/scripts/serve-dashboard.js`, `.agents/scripts/verify-sdd-integrity.js`, `.claude/hooks/protect-task-scaffolding.sh` | TASK-01 | `verify-sdd-integrity.js` OK |
| [x] | TASK-03 | feat | Implement NextEditor `ai-sdd-board` plugin and Cockpit SPA | `.nexteditor/plugins/ai-sdd-board/main.py`, `.agents/dashboard/dist/index.html` | TASK-02 | Plugin `running`, HTTP 200 on `:3000` |
