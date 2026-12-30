# Task List: Fix Windows CI Python Plugin Timeouts and Codespell False Positives — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | fix | Add known false positives (`ACI,allEdges,nd,mede`) to Codespell ignore list | `.github/workflows/codespell.yml` | None | Added `ACI,allEdges,nd,mede` to `--ignore-words-list` |
| [x] | TASK-02 | test | Increase Windows CI cold-start RPC timeout in `TestStartConfiguredPlugins` | `cmd/svcs/main_test.go` | TASK-01 | Increased timeout `2s -> 10s`; `cmd/svcs` PASS (4.039s) |
| [x] | TASK-03 | test | Increase Windows CI cold-start RPC timeouts and warm up subprocess before timeout test in `internal/plugin/host_test.go` | `internal/plugin/host_test.go` | TASK-02 | Added warmup ping + 10s/500ms timeouts; `internal/plugin` PASS (2.445s) |
| [x] | TASK-04 | review | Run full Go/Node/Python test suites, SDD integrity, spec drift, and review gate | `.github/workflows/codespell.yml`, `cmd/svcs/main_test.go`, `internal/plugin/host_test.go` | TASK-03 | 13/13 Go, 13/13 Node, 3/3 Python, SDD Integrity OK, Spec Drift OK |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
