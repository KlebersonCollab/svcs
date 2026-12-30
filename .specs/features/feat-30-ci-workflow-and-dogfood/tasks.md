# Task List: GitHub Actions CI Workflow and Dogfooding — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add unit test validating GitHub Actions CI workflow structure and required jobs | `.agents/scripts/ci-workflow.test.js` | None | `node --test` 3/3 pass |
| [x] | TASK-02 | feat | Create GitHub Actions CI workflow for Go CGO, Node, Python SDK, and SDD integrity | `.github/workflows/ci.yml` | TASK-01 | `ci-workflow.test.js` 3/3 pass; `svcs-dev.ps1 -Task test` 13/13 pkg pass |
| [x] | TASK-03 | review | Run full test suites, SDD review gate, and update STATE.md | `.specs/project/STATE.md` | TASK-02 | Node 13/13, Python 3/3, Go 13/13, `verify-sdd-integrity` pass |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
