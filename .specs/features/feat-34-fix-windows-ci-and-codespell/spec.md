# Feature Specification: Fix Windows CI Python Plugin Timeouts and Codespell False Positives

## Acceptance Criteria (BDD)

### AC-01: Codespell ignores known technical/identifier false positives
- **Given** the repository contains `ACI` in `AGENTS.md`, `allEdges` and `nd` in `internal/ui/static/index.html`, and `mede` in `docs/diagnostics/svcs-gap-audit.html`
- **When** `.github/workflows/codespell.yml` runs `codespell`
- **Then** `--ignore-words-list` includes `ACI,allEdges,nd,mede` and Codespell exits with code 0.
- **Sensor**: `.github/workflows/codespell.yml` inspection + GitHub Actions `Codespell` workflow green.

### AC-02: Python plugin tests tolerate Windows CI cold-start latency without weakening assertions
- **Given** `go test -count=1 ./...` runs concurrently on `windows-latest`
- **When** `TestStartConfiguredPlugins` (`cmd/svcs/main_test.go`) and `TestPythonPluginEchoAndLint` (`internal/plugin/host_test.go`) invoke the first JSON-RPC call on a freshly spawned Python subprocess
- **Then** the RPC call uses a 10-second timeout and asserts the exact expected JSON-RPC response payload.
- **Sensor**: `.\scripts\svcs-dev.ps1 -Task test` + GitHub Actions `Go CGO Build & Test (windows-latest)` green.

### AC-03: Stderr capture and respawn after timeout warms up subprocess before timing out
- **Given** `TestPluginStderrAndRespawnAfterTimeout` spawns a Python plugin subprocess
- **When** it warms up the subprocess with a `ping` call (10s timeout) and then invokes `hang` (500ms timeout while the plugin sleeps 5s after flushing stderr)
- **Then** `ErrPluginTimeout` is returned, `"plugin hanging on purpose"` is captured from stderr, and the subsequent `ping` call automatically respawns the plugin and succeeds.
- **Sensor**: `go test -v -run TestPluginStderrAndRespawnAfterTimeout ./internal/plugin` + GitHub Actions `windows-latest` green.
