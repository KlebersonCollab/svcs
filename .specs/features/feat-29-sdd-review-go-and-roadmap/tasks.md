# Task List: Support Go Test Runner in run-sdd-review.js and Sync ROADMAP.md — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add unit tests for `detectTestCommand()` covering Node (`package.json`) and Go (`go.mod` / `svcs-dev.ps1`) repos | `.agents/scripts/run-sdd-review.test.js` | None | `node .agents/scripts/run-sdd-review.test.js` 3/3 pass |
| [x] | TASK-02 | feat | Export and implement `detectTestCommand()` in `run-sdd-review.js` for Go repos without `package.json` | `.agents/scripts/run-sdd-review.js` | TASK-01 | `run-sdd-review.test.js` 3/3 pass |
| [x] | TASK-03 | docs | Mark completed milestones `M1`–`M5` as `[x]` in `ROADMAP.md` and update `STATE.md` | `.specs/project/ROADMAP.md`, `.specs/project/STATE.md` | TASK-02 | Updated M1–M5 `[x]` & STATE.md |
| [x] | TASK-04 | review | Run `run-sdd-review.js feat-29-sdd-review-go-and-roadmap` and verify `Verdict: APPROVED` | `.agents/scripts/run-sdd-review.js`, `.specs/project/ROADMAP.md` | TASK-03 | `run-sdd-review.js` APPROVED (exit 0) |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
