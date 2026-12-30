# Specification: Finalize Partial Audit Gaps (`feat-21-finish-partial-gaps`)

## Acceptance Criteria (BDD)

### AC-1: Overlay Rename Shadows Old Symbol Name
- **Given** a base symbol `OldName` patched/renamed to `NewName` inside an `Intent Namespace`
- **When** `FindSymbolsByName(ctx, "OldName")` is called on that namespace overlay
- **Then** `OldName` is NOT returned (0 results), while `FindSymbolsByName(ctx, "NewName")` returns the renamed symbol.
- **Sensor**: `go test -v ./internal/namespace/...`

### AC-2: Atomic Transactional `CommitChangeSet`
- **Given** an `Intent Namespace` with patched symbols and edges
- **When** `CommitChangeSet` persists the `ChangeSet` to `SQLiteStore`
- **Then** symbols, edges, and `ChangeSet` are committed inside a single SQLite transaction (`BEGIN IMMEDIATE ... COMMIT`).
- **Sensor**: `go test -v ./internal/graph/...`

### AC-3: Variadic/Default Arity & Parameter Type Conflict Detection
- **Given** a Go/Python callee with variadic (`...`, `*args`) or default (`=`) parameters, or a typed signature change (`int` -> `string`)
- **When** `CheckCallerContract` runs
- **Then** compatible variadic/default call sites do NOT produce false positives, and incompatible parameter type changes DO produce a `ContractConflict`.
- **Sensor**: `go test -v ./internal/merge/...`

### AC-4: CLI `config.json`, `runUI` Error Handling & `--help` Exit Codes
- **Given** `.svcs/config.json` with `mcp_http_addr`, or `--help` on `init`/`sync`/`serve`/`ui`
- **When** CLI helpers run
- **Then** `--help` returns exit code `0` across all subcommands and `config.json` `mcp_http_addr` is respected when `--http` is unset.
- **Sensor**: `go test -v ./cmd/svcs/...`
