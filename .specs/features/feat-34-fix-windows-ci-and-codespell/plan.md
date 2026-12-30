# Feature Plan: Fix Windows CI Python Plugin Timeouts and Codespell False Positives

## Context & Problem
GitHub Actions CI fails on two workflows:
1. **Codespell** (`.github/workflows/codespell.yml`): fails with exit code 65 on 4 false positives (`ACI` in `AGENTS.md`, `allEdges` and `nd` JS variable names in `internal/ui/static/index.html`, and Portuguese word `mede` in `docs/diagnostics/svcs-gap-audit.html`).
2. **CI (`windows-latest`)**: fails intermittently/consistently in Python subprocess plugin tests (`cmd/svcs/main_test.go:144`, `internal/plugin/host_test.go:61`, `internal/plugin/host_test.go:159`) because `go test ./...` runs 13 CGO packages concurrently on a 2-vCPU Windows runner, causing Python cold-start latency to exceed `2s` (and `200ms` in `TestPluginStderrAndRespawnAfterTimeout` before Python even emits stderr).

## Proposed Solution
1. Add `ACI,allEdges,nd,mede` to `--ignore-words-list` in `.github/workflows/codespell.yml`.
2. Increase Python plugin RPC startup/call timeouts in `cmd/svcs/main_test.go` (`TestStartConfiguredPlugins`) and `internal/plugin/host_test.go` (`TestPythonPluginEchoAndLint`, `TestPluginCrashRecovery`, `TestPluginStderrAndRespawnAfterTimeout`) from `2s` to `10s`.
3. In `TestPluginStderrAndRespawnAfterTimeout`, perform a warm-up `ping` RPC call (10s timeout) before triggering the `hang` call (500ms timeout against a 5s sleep) so the Python interpreter is guaranteed to be running and reading stdin when stderr capture and timeout recovery are verified.

## Scope & Boundaries
- **In Scope**: `.github/workflows/codespell.yml`, `cmd/svcs/main_test.go`, `internal/plugin/host_test.go`.
- **Out of Scope**: Production plugin host implementation (`internal/plugin/host.go`), workflow runner OS/versions.
