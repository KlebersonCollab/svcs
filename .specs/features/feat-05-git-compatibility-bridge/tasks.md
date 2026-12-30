# Task List: Git Compatibility Bridge (`feat-05-git-compatibility-bridge`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write tests for `svcs init` Git repo ingestion and `.git/info/exclude` protection | `internal/bridge/init_test.go` | None | Created `internal/bridge/init_test.go` |
| [x] | TASK-02 | feat | Implement `svcs init` Git walker and baseline `AST Graph` indexer | `internal/bridge/init.go` | TASK-01 | `go vet`, `go test ./internal/bridge/...` (2/2 PASS) |
| [x] | TASK-03 | test | Write tests for `svcs sync` (clean commit projection, formatted Semantic Diff + Proof, external HEAD re-index) | `internal/bridge/sync_test.go` | TASK-02 | Created `internal/bridge/sync_test.go` |
| [x] | TASK-04 | feat | Implement `svcs sync` bidirectional Git bridge and wire `init`/`sync` in CLI | `internal/bridge/sync.go`, `cmd/svcs/main.go` | TASK-02, TASK-03 | `go vet`, `go test ./internal/bridge/... ./cmd/svcs/...` (5/5 + 3/3 PASS) |
| [x] | TASK-05 | test | Write end-to-end multi-agent integration test (2 parallel namespaces + contract conflict + `svcs sync`) | `tests/integration/multi_agent_e2e_test.go` | TASK-04 | `go test -v ./tests/integration/...` (`TestMultiAgentEndToEndWorkflow` PASS) |
| [x] | TASK-06 | review | Run full Go + Python sensor suite across the entire repository | `cmd/`, `internal/`, `tests/` | TASK-05 | `go vet ./...`, `go test -count=1 ./...` (11/11 pkgs PASS), `go build` exit 0, `python unittest` (3/3 PASS), `verify-sdd-integrity.js` OK |
