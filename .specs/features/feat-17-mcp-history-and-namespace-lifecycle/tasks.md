# Task List: MCP HistoryProvider and Namespace Lifecycle — MetaGPT SOP Schema Contract

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Tasks must be executed top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task must modify at most 1–3 specific target files.
- **Decoupled Test Setup**: Test harness (`Type: test`) MUST precede implementation tasks (`Type: feat`).
- **Sensor Evidence Gate**: Mark complete `[x]` ONLY after passing build, lint, and test sensors with recorded evidence.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add unit tests for `BuildChangeSet` proof validation and `CommitChangeSet` namespace auto-discard, plus MCP lifecycle & history tests | `internal/graph/changeset_test.go`, `internal/mcp/lifecycle_test.go` | None | `go test -v -count=1 ./internal/mcp/... ./internal/graph/...` PASS |
| [x] | TASK-02 | feat | Implement `GraphHistoryProvider` in `internal/mcp/history.go` | `internal/mcp/history.go` | TASK-01 | `TestGraphHistoryProviderAndFallback` PASS |
| [x] | TASK-03 | feat | Add `namespace_list`, `namespace_discard`, and `history_why` fallback in `internal/mcp/tools.go` | `internal/mcp/tools.go` | TASK-02 | `TestMCPNamespaceListDiscardAndAutoCloseOnCommit` PASS |
| [x] | TASK-04 | feat | Auto-discard namespace on `CommitChangeSet` and enforce strict `VerificationProof` validation in `BuildChangeSet` | `internal/graph/changeset.go` | TASK-01 | `TestBuildChangeSet_MissingIntentRejected`, `TestHistoryWhyLineage` PASS |
| [x] | TASK-05 | review | Wire `NewGraphHistoryProvider` in `cmd/svcs/main.go`, run `go test -v -count=1 ./internal/mcp/... ./internal/graph/...` and `verify-sdd-integrity.js` | `cmd/svcs/main.go`, `.specs/features/feat-17-mcp-history-and-namespace-lifecycle/tasks.md` | TASK-02, TASK-03, TASK-04 | `internal/mcp` & `internal/graph` PASS; `verify-sdd-integrity.js` exit 0 |
