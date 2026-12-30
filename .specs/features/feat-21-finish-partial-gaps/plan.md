# Implementation Plan: Finalize Partial Audit Gaps (`feat-21-finish-partial-gaps`)

## 1. Problem Statement & Motivation
Six items in `docs/diagnostics/svcs-gap-audit.html` remained in **Partial** status after Phases 1–4. This feature closes all remaining partial gaps cleanly.

## 2. Proposed Solution
1. **Overlay Rename Shadowing (`internal/namespace/manager.go`)**: In `FindSymbolsByName`, check `namespace_symbols` by `id` so any base symbol modified/renamed in the overlay is suppressed when querying its old name.
2. **Transactional `CommitChangeSet` (`internal/store/sqlite.go`, `internal/graph/changeset.go`)**: Add `WithTx` / transaction support on `SQLiteStore` so `CommitChangeSet` commits symbols, edges, and `ChangeSet` atomically.
3. **Variadic, Default & Type-Aware Contracts (`internal/merge/contract.go`)**: Support variadic (`...`, `*args`, `**kwargs`) and default (`=`) parameter ranges (`minArgs..maxArgs`) and compare normalized parameter type signatures when arity is unchanged.
4. **Deleted File Cleanup in `renderStoreFilesToDisk` (`internal/bridge/sync.go`)**: Remove files from disk when a ChangeSet's `SemanticDiff` records `"action":"deleted"` and 0 symbols remain for that `file_path`.
5. **CLI `config.json` & Error/Help Consistency (`cmd/svcs/main.go`)**: Load `mcp_http_addr` from `.svcs/config.json` in `runServe` when `--http` is not explicitly passed, fail loudly on DB errors in `runUI`, and return exit code `0` for `--help` across all subcommands.
6. **Update `docs/diagnostics/svcs-gap-audit.html`**: Reclassify all 6 partial items to **Corrigida**.

## 3. Scope & File Boundaries
- `internal/namespace/manager.go`, `internal/namespace/namespace_test.go`
- `internal/store/sqlite.go`, `internal/graph/changeset.go`, `internal/graph/changeset_test.go`
- `internal/merge/contract.go`, `internal/merge/simulate_test.go`
- `internal/bridge/sync.go`, `internal/bridge/sync_test.go`
- `cmd/svcs/main.go`, `cmd/svcs/main_test.go`
- `docs/diagnostics/svcs-gap-audit.html`
- `.specs/project/STATE.md`
