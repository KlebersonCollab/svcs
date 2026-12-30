# Task List: SVCS Cockpit Web UI & Config (`feat-07-svcs-cockpit-ui`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write HTTP handler tests for `/`, `/api/status`, `/api/graph`, `/api/namespaces`, `/api/changesets`, and `/api/config` | `internal/ui/server_test.go` | None | Created `internal/ui/server_test.go` |
| [x] | TASK-02 | feat | Implement `internal/ui` HTTP handler, `.svcs/config.json` persistence, and embedded Cockpit HTML | `internal/ui/server.go`, `internal/ui/static/index.html` | TASK-01 | `go vet`, `go test ./internal/ui/...` (2/2 PASS) |
| [x] | TASK-03 | feat | Wire `svcs ui [--addr] [--data-dir] [--no-open]` in CLI | `cmd/svcs/main.go`, `cmd/svcs/main_test.go` | TASK-02 | `go test ./cmd/svcs/...` (4/4 subtests PASS) |
| [x] | TASK-04 | review | Run full Go + Python + `verify-sdd-integrity.js` sensor suite | `internal/ui/`, `cmd/svcs/` | TASK-03 | `go vet ./...`, `go test -count=1 ./...` (13/13 pkgs PASS), `go build` exit 0, `python unittest` (3/3 PASS), `verify-sdd-integrity.js` OK |
