# Specification: Core Trust Hardening, Sandbox Tombstones, and symbol_add MCP Tool

## 1. User Stories
- **US-1**: As an AI coding agent, I want to call `symbol_add` via MCP to create new symbols or files inside an `Intent Namespace` so that I never bypass SVCS with raw filesystem writes.
- **US-2**: As an AI coding agent, I want `namespace_verify` to apply symbol deletions (tombstones) and run a compile/typecheck even when 0 tests are mapped so that broken code cannot pass verification.
- **US-3**: As a repository maintainer, I want `namespace_commit` to reject stale or forged `VerificationProof`s whose `overlay_hash` does not match the current `Intent Namespace` state so that every verified `ChangeSet` is cryptographically bound to what was actually tested.
- **US-4**: As an AI coding agent, I want `history_why` to resolve `ChangeSet`s via an indexed `changeset_symbols` SQLite table instead of scanning and unmarshaling every row.

## 2. Business Rules & Invariants
- **BR-1 (`symbol_add`)**: `symbol_add` MUST validate `intent_id`, `file_path`, and `code` via Tree-sitter (`Manager.AddSymbol`) and reject syntax errors or missing symbol declarations with `ErrCodeInvalidParams` / `ErrInvalidSymbolPatch`.
- **BR-2 (Tombstone Materialization)**: `MaterializeWorkspace` MUST remove symbol bodies for all `ListDeletedSymbolIDs` from their target files in the `Ephemeral Workspace`, and delete the materialized file if no base or overlay symbols remain in it.
- **BR-3 (Hardlink Optimization)**: `LinkOrCopyFile` MUST attempt `os.Link` first when `ForceCopyFallback` is `false` and fall back to file copy on cross-device/permission errors.
- **BR-4 (Compile-First Verification)**: When `FindAffectedTests` returns 0 tests, `VerifyNamespace` MUST run a compile/typecheck check for the workspace ecosystem (`go test -run=^$ ./...`, `python -m py_compile` on changed `.py` files, `cargo check`, `tsc --noEmit`) rather than returning `ExitCode: 0` unconditionally. If no supported compiler/manifest is present, it may return `ExitCode: 0` with `command: "noop"`.
- **BR-5 (Strict `overlay_hash` Binding)**: `VerificationProof` MUST include `overlay_hash` (SHA-256 of sorted overlay symbols and tombstones). `BuildChangeSet` / `CommitChangeSet` MUST reject proofs where `overlay_hash` is missing or does not match the current `Intent Namespace` `overlay_hash` when `allow_unverified` is `false`.
- **BR-6 (Indexed History)**: `SQLiteStore` MUST maintain `changeset_symbols(changeset_id, symbol_id, symbol_name, change_type)` on `SaveChangeSet` and backfill existing `changesets` on `OpenSQLite`. `GraphHistoryProvider.Why` MUST query `changeset_symbols` using indexed SQL.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: `symbol_add` via MCP creates and verifies a new symbol**
  - **Given** an active `Intent Namespace` in a Go repository
  - **When** an agent calls `symbol_add` with `intent_id`, `file_path`, and valid Go function `code`, then calls `namespace_verify` and `namespace_commit`
  - **Then** the new symbol is persisted in the `AST Graph` and the `VerificationProof` contains a matching `overlay_hash`.
- **AC-2: Indexed `history_why` returns causal `ChangeSet`s**
  - **Given** committed `ChangeSet`s in SQLite
  - **When** `GraphHistoryProvider.Why` queries by `symbol_id` or `symbol_name`
  - **Then** matching `ChangeSet`s are returned in reverse chronological order via `changeset_symbols` without full-table JSON scanning.

### Input & Validation Scenarios
- **AC-3: `namespace_commit` rejects stale or unbound `VerificationProof`**
  - **Given** an `Intent Namespace` verified at state S1 (`overlay_hash = H1`)
  - **When** the agent patches a symbol again (changing `overlay_hash` to `H2`) and calls `namespace_commit` with the old proof `H1` (or a manual `{"exit_code":0}` without `overlay_hash`) while `allow_unverified` is `false`
  - **Then** `namespace_commit` fails with `ErrVerificationFailed`.

### Edge Cases & Exceptions (Resilience)
- **AC-4: Tombstone deletion breaks caller during `namespace_verify`**
  - **Given** symbol `A` calls symbol `B` and `TestA` verifies `A`
  - **When** an agent calls `symbol_delete` on `B` and runs `namespace_verify`
  - **Then** `MaterializeWorkspace` removes `B` from the workspace and `namespace_verify` fails compilation/tests instead of passing with the stale copy of `B`.
- **AC-5: Compile-first catches syntax/type errors with 0 mapped tests**
  - **Given** a Go package with no `_test.go` files and an invalid type reference patched into a function
  - **When** `namespace_verify` runs
  - **Then** `VerifyNamespace` executes `go test -run=^$ ./...` and returns `ErrVerificationFailed` with non-zero `exit_code`.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `symbol_add.code` | `"func Add(a, b int) int { return a + b }"` | `""`, `"func broken("`, `"// comment only"` |
| `VerificationProof.overlay_hash` | 64-char hex matching `ComputeOverlayHash` | `""`, mismatched hash from prior patch, `allow_unverified: false` |
| `symbol_id` (tombstone) | Existing `sym_...` in base store | Non-existent `sym_...`, all symbols in a file deleted |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Go Tests | `.\scripts\svcs-dev.ps1 -Task test` | 100% pass across all Go packages |
| Go Vet / Lint | `go vet ./...` | 0 errors |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | 100% pass |
