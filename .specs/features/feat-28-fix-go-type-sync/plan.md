# Plan: Fix Go type_declaration Body Extraction and Scoped Sync Rendering

## 1. Problem Statement & Motivation
Commit `c4ff25f` (projected by `svcs sync`) stripped the `type ` keyword from 51 Go `type` declarations across 21 `.go` files, breaking Go compilation across the entire repository. Two defects caused this:
1. `parseGo` / `extractGoType` in `internal/parser/go_adapter.go` extracts `Body` from the child `type_spec` node (which omits the `type` keyword belonging to `type_declaration`) while recording `StartLine` at the `type_declaration` line.
2. `renderStoreFilesToDisk` in `internal/bridge/sync.go` rewrites every file in the `symbols` table to disk during `svcs sync`, even files untouched by the synced `ChangeSet`.

## 2. Scope & Boundaries
- **In Scope**:
  - Restore the 21 Go files corrupted by commit `c4ff25f` back to valid Go syntax.
  - Fix `extractGoType` in `internal/parser/go_adapter.go` so standalone `type_declaration` symbols preserve the `type ` keyword in `Body` (while keeping grouped `type ( ... )` specs intact).
  - Scope `renderStoreFilesToDisk` in `internal/bridge/sync.go` to only rewrite files referenced by the synced `ChangeSet`'s `SemanticDiff` (when available).
  - Add regression tests in `internal/parser/parser_test.go` and `internal/bridge/sync_test.go`.
  - Rebuild `.svcs/bin/svcs.exe`, run full Go + hook test suites, and update `.specs/project/STATE.md`.
- **Out of Scope**:
  - Modifying non-Go language adapters or rewriting historical Git commits.

## 3. High-Level Approach
1. Restore the 21 corrupted Go files from `7d9e095` so the Go toolchain compiles again.
2. Write failing regression tests for Go `type` declaration round-trip and scoped `sync` rendering.
3. Update `go_adapter.go` and `sync.go` to pass the regression tests, rebuild `svcs.exe`, and run full verification.

## 4. Dependencies & Prerequisites
- `feat-01-ast-graph-store` (`internal/parser/go_adapter.go`)
- `feat-05-git-compatibility-bridge` (`internal/bridge/sync.go`)

## 5. Architectural Decision Records (ADRs)
- Consistent with ADR-0001 (Go + `go-tree-sitter` + SQLite WAL) and ADR-0004 (Git Compatibility Bridge). No new ADR required.
