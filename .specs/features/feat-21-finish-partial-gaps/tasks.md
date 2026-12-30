# Task List: Finalize Partial Audit Gaps (`feat-21-finish-partial-gaps`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | feat | Suppress renamed base symbols in `FindSymbolsByName` + add test | `internal/namespace/manager.go`, `internal/namespace/namespace_test.go` | None | `TestNamespaceRenameShadowsOldName` PASS |
| [x] | TASK-02 | feat | Add `WithTx` atomic transaction to `SQLiteStore` and `CommitChangeSet` | `internal/store/sqlite.go`, `internal/graph/changeset.go`, `internal/graph/changeset_test.go` | TASK-01 | `SQLiteStore.WithTx` + `internal/graph` PASS |
| [x] | TASK-03 | feat | Support variadic/default param ranges and type-change conflicts in `CheckCallerContract` + tests | `internal/merge/contract.go`, `internal/merge/simulate_test.go` | TASK-02 | `TestCheckCallerContractVariadicDefaultAndTypes` (6/6 PASS) |
| [x] | TASK-04 | feat | Remove deleted files in `renderStoreFilesToDisk`, wire `config.json` `mcp_http_addr`, `runUI` DB checks, and `--help` exit `0` | `internal/bridge/sync.go`, `internal/bridge/sync_test.go`, `cmd/svcs/main.go`, `cmd/svcs/main_test.go` | TASK-03 | `cmd/svcs` & `internal/bridge` PASS |
| [x] | TASK-05 | review | Update `docs/diagnostics/svcs-gap-audit.html`, rebuild `.svcs/bin/svcs.exe`, run full suite, and update `STATE.md` | `docs/diagnostics/svcs-gap-audit.html`, `.specs/project/STATE.md` | TASK-04 | `go vet ./...`, `go test -count=1 ./...` (13/13 PASS), `verify-sdd-integrity.js` OK |
