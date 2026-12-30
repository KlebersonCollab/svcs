# Plan: Multi-Agent Merge Apply, Base-Drift Rebase, Surgical Symbol Revert, and Advisory Leases

## 1. Problem Statement & Motivation
1. `merge_simulate` is dry-run only; parallel agents that simulate cleanly have no first-class `merge_apply` tool to materialize a combined `Intent Namespace`.
2. `namespace_commit` does not detect if the base `AST Graph` advanced on the same symbols since `namespace_fork`, risking silent overwrites; there is no `namespace_rebase`.
3. Reverting a single symbol without discarding unrelated edits in the same file/namespace requires `symbol_revert` backed by historical symbol snapshots.
4. Parallel agents have no visibility into which symbols are currently claimed by sibling `Intent Namespace`s (advisory symbol leases).

## 2. Scope & Boundaries
- **In Scope**:
  - `merge.Apply` (`internal/merge/apply.go`) + `merge_apply` MCP tool.
  - `namespace_base_hashes` tracking, base-drift detection on `CommitChangeSet` (`CheckBaseDrift`), and `Manager.Rebase` + `namespace_rebase` MCP tool.
  - `symbol_snapshots` persistence in `internal/store/sqlite.go`, `Manager.RevertSymbol`, and `symbol_revert` MCP tool.
  - Advisory symbol leases in `namespace_list` and `symbol_patch` / `symbol_delete` warnings.
  - Register `merge_apply`, `namespace_rebase`, `symbol_revert` in `ptcBoundTools` (`svcs_exec`).
- **Out of Scope**:
  - Executable architectural invariants (`.svcs/invariants.json`) and containerized sandbox (Phase D).

## 3. High-Level Approach
- `merge.Apply` runs `merge.Simulate`, forks `target_ns`, and atomically writes combined overlay symbols, edges, and tombstones.
- `namespace_base_hashes` records the base `ContentHash` when a symbol is first patched or deleted in an `Intent Namespace`; `Rebase` checks for base-drift conflicts and updates base hashes when conflict-free.
- `symbol_snapshots` stores pre/post symbol bodies per `ChangeSet` so `symbol_revert` can restore any symbol to a prior `ChangeSet` or clear uncommitted overlay changes.

## 4. Dependencies & Prerequisites
- `feat-35` and `feat-36` complete.

## 5. Architectural Decision Records (ADRs)
- Aligns with ADR-0001 (SQLite WAL) and ADR-0004 (MCP).
