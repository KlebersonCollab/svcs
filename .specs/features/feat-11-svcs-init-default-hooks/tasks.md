# Task List: Install Default Lifecycle Hooks in `svcs init` (`feat-11-svcs-init-default-hooks`)

## Sequence Guidelines (MetaGPT SOP)
- **Strict Sequential Order**: Execute top-to-bottom without reordering or cherry-picking.
- **Atomic File Boundaries**: Each task modifies at most 1–3 target files.

## Implementation Tasks

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Write tests for default hook installation, merge preservation, clean git status, and `NoHooks: true` opt-out | `internal/bridge/init_hooks_test.go` | None | Created `internal/bridge/init_hooks_test.go` |
| [x] | TASK-02 | feat | Embed `svcs-hook.js` in `internal/bridge/assets/svcs-hook.js` and implement `installDefaultHooks` in `internal/bridge/hooks.go` | `internal/bridge/assets/svcs-hook.js`, `internal/bridge/hooks.go` | TASK-01 | Embedded `svcs-hook.js` and implemented `installDefaultHooks` |
| [x] | TASK-03 | feat | Wire `NoHooks` in `internal/bridge/init.go` (`ensureGitExclude` + `installDefaultHooks`) and `--no-hooks` flag in `cmd/svcs/main.go` | `internal/bridge/init.go`, `cmd/svcs/main.go` | TASK-02 | Wired `NoHooks` in `Init` and `--no-hooks` in `svcs init` |
| [x] | TASK-04 | review | Rebuild `.svcs/bin/svcs.exe`, run full Go + Node + Python + SDD verification suite, and update `.specs/project/STATE.md` | `.specs/project/STATE.md`, `internal/bridge/init.go`, `cmd/svcs/main.go` | TASK-03 | `go vet ./...`, `go test -count=1 ./...` (13/13 PASS), `node --test` (6/6 PASS), `python unittest` (3/3 PASS), `verify-sdd-integrity.js` OK |
