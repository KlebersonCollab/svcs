# Specification: Multi-Agent Merge Apply, Base-Drift Rebase, Surgical Symbol Revert, and Advisory Leases

## 1. User Stories
- **US-1**: As a coordinator agent, I want `merge_apply` so that I can combine two conflict-free `Intent Namespace`s into a single verifiable namespace.
- **US-2**: As an AI coding agent, I want `namespace_commit` to detect base-drift on symbols I modified and `namespace_rebase` to cleanly replay non-conflicting edits onto the latest base.
- **US-3**: As an AI coding agent, I want `symbol_revert` so that I can roll back a single symbol to its base or prior `ChangeSet` state without losing sibling edits.
- **US-4**: As a multi-agent swarm, I want `namespace_list` and `symbol_patch` to surface advisory symbol leases so agents know when another namespace is already editing the same symbol.

## 2. Business Rules & Invariants
- **BR-1 (`merge_apply`)**: `merge_apply` MUST run `merge.Simulate` first and abort with `ErrSymbolCollision` or `ErrContractConflict` without creating `target_ns` if conflicts exist.
- **BR-2 (Base-Drift & `namespace_rebase`)**: `PatchSymbol` and `DeleteSymbol` MUST record the base symbol's `ContentHash` in `namespace_base_hashes`. When `CheckBaseDrift` is enabled, `CommitChangeSet` MUST fail with `ErrBaseDrift` if a touched symbol's base `ContentHash` changed. `namespace_rebase` MUST detect conflicting base edits and update `namespace_base_hashes` when conflict-free.
- **BR-3 (`symbol_revert`)**: Calling `symbol_revert` with empty `changeset_id` MUST clear the symbol's uncommitted overlay/tombstone in `intent_id`; calling with a `changeset_id` MUST restore the symbol's snapshot from `symbol_snapshots` into the overlay.
- **BR-4 (Advisory Leases)**: `namespace_list` MUST include `touched_symbols` and `overlaps` for active namespaces; `symbol_patch` MUST include `advisory_warnings` when another open namespace touches the same `symbol_id`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: `merge_apply` combines disjoint same-file edits**
  - **Given** `ns-a` patches `FuncA` and `ns-b` patches `FuncB` in the same file
  - **When** `merge_apply` is called with `ns_a`, `ns_b`, and `target_ns`
  - **Then** `target_ns` contains both patched symbols and can be verified and committed.
- **AC-2: `namespace_rebase` replays conflict-free edits after base advances**
  - **Given** `ns-1` forked and patched `FuncA` while `FuncB` was committed to base (no drift on `FuncA`)
  - **When** `namespace_rebase` is called for `ns-1`
  - **Then** `ns-1` rebases cleanly with `rebased: true` and 0 conflicts.
- **AC-3: `symbol_revert` restores a single symbol from a prior `ChangeSet`**
  - **Given** `cs-1` committed `CalculateTax` v1 and `cs-2` committed `CalculateTax` v2
  - **When** an agent calls `symbol_revert` on `CalculateTax` with `changeset_id: cs-1` inside `ns-rev`
  - **Then** `ns-rev` contains `CalculateTax` v1 while leaving other symbols untouched.
- **AC-4: Advisory leases surface overlapping namespaces**
  - **Given** `ns-1` has patched `sym_1`
  - **When** `ns-2` patches `sym_1` or `namespace_list` is called
  - **Then** `advisory_warnings` / `overlaps` report `ns-1` on `sym_1`.

### Input & Validation Scenarios
- **AC-5: `merge_apply` rejects conflicting namespaces**
  - **Given** `ns-a` and `ns-b` both modify `FuncA` differently
  - **When** `merge_apply` is called
  - **Then** it fails with `ErrSymbolCollision` and does not create `target_ns`.

### Edge Cases & Exceptions (Resilience)
- **AC-6: Base-drift blocks stale commit until rebased**
  - **Given** `ns-stale` patched `FuncA`, then another commit modified `FuncA` in base
  - **When** `namespace_commit` is called for `ns-stale`
  - **Then** it fails with `ErrBaseDrift` rather than silently overwriting the newer base commit.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `merge_apply.target_ns` | `"ns-merged"`, `""` (auto-named) | Existing namespace ID |
| `symbol_revert.changeset_id` | `""` (clear overlay), `"cs_..."` | Unknown `cs_...` (`ErrNotFound`) |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Go Tests | `.\scripts\svcs-dev.ps1 -Task test` | 100% pass across all Go packages |
| Go Vet | `go vet ./...` | 0 errors |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | 100% pass |
