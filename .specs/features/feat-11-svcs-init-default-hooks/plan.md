# Implementation Plan: Install Default Lifecycle Hooks in `svcs init` (`feat-11-svcs-init-default-hooks`)

## 1. Problem Statement & Motivation
Currently, `.agents/hooks.json` and `.agents/scripts/svcs-hook.js` only exist in the SVCS repository itself. When a user installs `svcs` once and runs `svcs init` in a new project, the target repository does not get the Antigravity lifecycle hooks (`SessionStart`, `PreToolUse`, `Stop`) by default.

## 2. Proposed Solution
1. Embed `svcs-hook.js` inside `internal/bridge/assets/svcs-hook.js` using `//go:embed`.
2. Add `NoHooks bool` to `bridge.InitOptions` and `--no-hooks` flag to `svcs init` in `cmd/svcs/main.go` (defaulting to `false`, so hooks are installed by default).
3. In `internal/bridge/hooks.go`, implement `installDefaultHooks(repoDir)`:
   - Writes `.agents/scripts/svcs-hook.js` (creating `.agents/scripts/` if needed).
   - Reads `.agents/hooks.json` if present (or starts with `{}`), merges `svcs-workflow-gate`, `svcs-namespace-commit-gate`, and `svcs-sync-stop-gate` while preserving any existing hook entries, and writes formatted JSON.
4. In `ensureGitExclude(repoDir, includeHooks)`, exclude `.svcs/` and (when hooks are installed) `.agents/hooks.json` and `.agents/scripts/svcs-hook.js` in `.git/info/exclude` so `git status` remains clean out of the box (while teams that explicitly `git add -f` them can still track them).
5. Add unit tests in `internal/bridge/init_hooks_test.go` and rebuild `.svcs/bin/svcs.exe`.

## 3. Scope & File Boundaries
- `internal/bridge/assets/svcs-hook.js`
- `internal/bridge/hooks.go`
- `internal/bridge/init.go`
- `internal/bridge/init_hooks_test.go`
- `cmd/svcs/main.go`
- `.specs/project/STATE.md`
