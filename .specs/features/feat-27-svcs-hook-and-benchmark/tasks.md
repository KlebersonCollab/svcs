# Task List: SVCS hook MCP tool injection and performance benchmark — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | feat | Inject all 11 SVCS MCP tool signatures in SessionStart hook and verify tests | `.agents/scripts/svcs-hook.js`, `.agents/scripts/svcs-hook.test.js` | None | `svcs-hook.test.js` (7/7) |
| [x] | TASK-02 | docs | Replace gap audit report with real WITH vs WITHOUT SVCS performance benchmark | `docs/diagnostics/svcs-gap-audit.html` | TASK-01 | `graph_query` 3.21x, `-50.4%` tokens |
| [x] | TASK-03 | fix | Include VerificationProof command/output on namespace_verify error, anchor /svcs in .gitignore, and fix AddPatterns leading slash | `internal/mcp/tools.go`, `internal/ignore/ignore.go`, `.gitignore` | TASK-02 | `namespace_verify` + `namespace_commit` + `history_why` pass |

## Schema Dictionary
- **Status**: `[ ]` (Pending) | `[x]` (Verified Complete).
- **ID**: `TASK-01`, `TASK-02`, etc.
- **Type**: `test` | `feat` | `fix` | `refactor` | `docs` | `review`.
- **Target Files**: Concrete relative file paths.
- **Dependencies**: Comma-separated preceding task IDs or `None`.
- **Evidence**: Commit hash (`git rev-parse --short HEAD`) + sensor output snippet.
