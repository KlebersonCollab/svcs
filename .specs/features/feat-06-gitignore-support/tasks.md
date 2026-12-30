# Task List: Gitignore & Ignore Filter Support (`feat-06-gitignore-support`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write unit tests for `.gitignore` / `.svcsignore` parsing, globs, directories, and `!` negation | `internal/ignore/ignore_test.go` | None | Created `internal/ignore/ignore_test.go` |
| [x] | TASK-02 | feat | Implement `internal/ignore` zero-dependency `Matcher` | `internal/ignore/ignore.go` | TASK-01 | `go vet`, `go test ./internal/ignore/...` (2/2 PASS) |
| [x] | TASK-03 | feat | Integrate `ignore.LoadFromDir` into `walkRepoFiles` in `bridge.Init` with regression test | `internal/bridge/init.go`, `internal/bridge/init_test.go` | TASK-02 | `go test ./internal/bridge/...` (`TestInitNonGitRespectsGitignoreAndSvcsignore` PASS) |
| [x] | TASK-04 | feat | Integrate `ignore.LoadFromDir` into `MaterializeWorkspace` in `sandbox` with regression test | `internal/sandbox/materialize.go`, `internal/sandbox/sandbox_test.go` | TASK-02 | `go test ./internal/sandbox/...` (`TestMaterializeWorkspace_SkipsGitignoredFiles` PASS) |
| [x] | TASK-05 | review | Run full Go + Python + `verify-sdd-integrity.js` sensor suite | `internal/ignore/`, `internal/bridge/`, `internal/sandbox/` | TASK-03, TASK-04 | `go vet ./...`, `go test -count=1 ./...` (12/12 pkgs PASS), `go build` exit 0, `python unittest` (3/3 PASS), `verify-sdd-integrity.js` OK |
