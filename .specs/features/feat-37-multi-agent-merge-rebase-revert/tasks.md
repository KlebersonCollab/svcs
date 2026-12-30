# Tasks: Multi-Agent Merge Apply, Base-Drift Rebase, Surgical Symbol Revert, and Advisory Leases

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add failing tests for `merge_apply`, base-drift + `namespace_rebase`, `symbol_revert`, and advisory symbol leases | `internal/merge/apply_test.go`, `internal/namespace/rebase_revert_test.go`, `internal/mcp/phase_c_test.go` | None | Tests written & verified |
| [x] | TASK-02 | feat | Implement `merge.Apply` in `internal/merge/apply.go` | `internal/merge/apply.go` | TASK-01 | `go test ./internal/merge` PASS |
| [x] | TASK-03 | feat | Add `symbol_snapshots` in `internal/store/store.go` + `internal/store/sqlite.go` and persist snapshots on `CommitChangeSet` | `internal/store/store.go`, `internal/store/sqlite.go`, `internal/graph/changeset.go` | TASK-01 | `go test ./internal/store ./internal/graph` PASS |
| [x] | TASK-04 | feat | Implement `namespace_base_hashes`, base-drift detection, `Rebase`, `RevertSymbol`, and advisory leases in `internal/namespace/manager.go` + `patch.go` | `internal/namespace/manager.go`, `internal/namespace/patch.go` | TASK-03 | `go test ./internal/namespace` (`TestRebaseBaseDriftAndSymbolRevert`) PASS |
| [x] | TASK-05 | feat | Wire `merge_apply`, `namespace_rebase`, `symbol_revert`, advisory warnings, and `CheckBaseDrift` into `internal/mcp/tools.go` and `internal/mcp/ptc.go` | `internal/mcp/tools.go`, `internal/mcp/ptc.go` | TASK-02, TASK-04 | `go test ./internal/mcp` (`TestMCPPhaseC_MergeApplyRebaseRevertAndLeases`) PASS |
| [x] | TASK-06 | review | Run full Go test suite, `run-sdd-review.js feat-37-multi-agent-merge-rebase-revert`, and update `STATE.md` / `ROADMAP.md` | `.specs/project/STATE.md`, `.specs/project/ROADMAP.md` | TASK-05 | 13/13 Go packages PASS |
