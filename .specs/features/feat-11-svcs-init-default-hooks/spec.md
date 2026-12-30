# Specification: Install Default Lifecycle Hooks in `svcs init` (`feat-11-svcs-init-default-hooks`)

## Acceptance Criteria (BDD)

### AC-1: `svcs init` Installs Default SVCS Lifecycle Hooks
- **Given** a fresh repository without `.agents/`
- **When** `bridge.Init` (or `svcs init`) runs with default options (`NoHooks: false`)
- **Then** `.agents/scripts/svcs-hook.js` is written from the embedded binary asset
- **And** `.agents/hooks.json` is created containing `svcs-workflow-gate` (`SessionStart`), `svcs-namespace-commit-gate` (`PreToolUse`), and `svcs-sync-stop-gate` (`Stop`)
- **And** `git status --porcelain` remains clean (`.svcs/`, `.agents/hooks.json`, and `.agents/scripts/svcs-hook.js` are listed in `.git/info/exclude`).
- **Sensor**: `go test -v ./internal/bridge/...`

### AC-2: Non-Destructive Merge With Existing `.agents/hooks.json`
- **Given** a repository that already has `.agents/hooks.json` with custom hooks (e.g., `sdd-context-gate`)
- **When** `bridge.Init` runs with `NoHooks: false`
- **Then** existing hook entries in `.agents/hooks.json` are preserved intact
- **And** the 3 SVCS hook entries are merged into `.agents/hooks.json`.
- **Sensor**: `go test -v ./internal/bridge/...`

### AC-3: Opt-Out via `--no-hooks` / `NoHooks: true`
- **Given** a fresh repository
- **When** `bridge.Init` runs with `NoHooks: true` (or `svcs init --no-hooks`)
- **Then** `.agents/` is not created.
- **Sensor**: `go test -v ./internal/bridge/... ./cmd/svcs/...`
