# Plan: Core Trust Hardening, Sandbox Tombstones, and symbol_add MCP Tool

## 1. Problem Statement & Motivation
An audit of the SVCS core implementation revealed five foundational correctness and trust gaps that limit autonomous AI agent safety and completeness:
1. `Manager.AddSymbol` exists in `internal/namespace/patch.go`, but `symbol_add` is not exposed as an MCP tool in `internal/mcp/tools.go`, preventing agents from creating new symbols or files via SVCS.
2. `sandbox.MaterializeWorkspace` ignores `ListDeletedSymbolIDs` tombstones and always copies unchanged files instead of using hardlinks with copy fallback.
3. `sandbox.VerifyNamespace` returns `exit_code: 0` without compiling when `len(affectedTests) == 0`, allowing syntax/type errors to pass unchallenged.
4. `graph.CommitChangeSet` accepts any JSON proof containing `{"exit_code":0}` without verifying that the proof was generated for the current `Intent Namespace` overlay state (`overlay_hash`), leaving `namespace_commit` vulnerable to stale or fabricated proofs.
5. `GraphHistoryProvider.Why` performs an O(N) full-table scan and JSON unmarshal over all `changesets` on every query instead of using an indexed SQLite table.

## 2. Scope & Boundaries
- **In Scope**:
  - Expose `symbol_add` MCP tool in `internal/mcp/tools.go` (backed by `Manager.AddSymbol`).
  - Materialize `ListDeletedSymbolIDs` tombstones in `internal/sandbox/materialize.go` and use hardlink-first (`os.Link`) with copy fallback for unchanged files.
  - Run compile/typecheck verification in `internal/sandbox/runner.go` when `len(affectedTests) == 0`.
  - Compute deterministic `overlay_hash` over sorted overlay symbols + tombstones, embed it in `VerificationProof`, and strictly enforce `proof.OverlayHash == currentOverlayHash` in `CommitChangeSet` (unless `allow_unverified: true`).
  - Add indexed `changeset_symbols` table in `internal/store/sqlite.go` (with automatic backfill on open) and update `GraphHistoryProvider.Why` to query it.
- **Out of Scope**:
  - Phase B (`graph_search` FTS5, `graph_query` views/token budgets, `impact_analyze`, `svcs_exec` PTC), Phase C (`merge_apply`, `namespace_rebase`, `symbol_revert`), and Phase D (invariants, container sandbox).

## 3. High-Level Approach
- **Deterministic Overlay Hash**: Define a canonical helper `ComputeOverlayHash(ctx, mgr, intentID)` hashing sorted `(symbol_id, content_hash, signature)` overlay rows and sorted `deleted_symbol_id` tombstones with SHA-256.
- **Tombstone-Aware Materialization**: Update `MaterializeWorkspace` to collect `ListDeletedSymbolIDs`, remove deleted symbol line ranges from patched files (and delete the file in the workspace if all base symbols in that file were deleted and no overlay symbols remain), and hardlink unchanged files when `ForceCopyFallback` is false.
- **Compile-First Fallback**: When `affectedTests` is empty, detect the project language/manifest in the materialized workspace and run a compile/typecheck command (`go test -run=^$ ./...`, `python -m py_compile`, `cargo check`, `npx tsc --noEmit`).
- **Indexed History**: Maintain `changeset_symbols(changeset_id, symbol_id, symbol_name, change_type)` inside `SaveChangeSet` and backfill existing rows during `OpenSQLite`.

## 4. Dependencies & Prerequisites
- `feat-01` through `feat-34` complete.

## 5. Architectural Decision Records (ADRs)
- Aligns with ADR-0001 (SQLite WAL), ADR-0003 (Ephemeral Materialized Workspace), and ADR-0004 (MCP stdio + Streamable HTTP).
