# Plan: Polyglot Sandbox Runner and Config Wiring

## 1. Problem Statement & Motivation
The sandbox test runner previously routed all non-Python symbols to `go test`, only recognized `Test`/`test_` prefixes instead of `sym.Kind == "test"`, ignored `.svcs/config.json`, used hardlinks in `LinkOrCopyFile` that could mutate `SourceDir`, hardcoded `package main` in `renderNewFile`, and the UI server capped `readAllSymbols` at 500 and `readAllChangeSets` at 200.

## 2. Scope & Boundaries
- **In Scope**:
  - Update `internal/sandbox/runner.go` for `sym.Kind == "test"`, `.svcs/config.json` loading, polyglot ecosystem test dispatch, and runtime env var forwarding in `sanitizedEnv`.
  - Update `internal/sandbox/materialize.go` for safe file copying in `LinkOrCopyFile` and Go package detection in `renderNewFile`.
  - Update `internal/ui/server.go` to raise `readAllSymbols` limit to `5000` and `readAllChangeSets` limit to `1000`.
  - Add unit tests in `internal/sandbox/sandbox_test.go` and `internal/ui/server_test.go`.
- **Out of Scope**:
  - Changes to `cmd/svcs/main.go`, `internal/mcp/`, `internal/bridge/`, `internal/namespace/`, or `internal/merge/`.

## 3. High-Level Approach
1. Extend `isTestSymbol` to check `sym.Kind == "test"`.
2. Load optional `.svcs/config.json` from `SourceDir` in `VerifyNamespace` to honor `go_test_cmd`, `python_test_cmd`, and `verification_timeout_seconds`.
3. Group affected tests by detected language/extension (`detectTestLanguage`) and dispatch ecosystem commands (`go test`, `pytest`, `cargo test`, `npm test`, `dotnet test`, `mvn test`/`gradle test`, or manifest fallback).
4. Forward runtime env vars (`CARGO_HOME`, `RUSTUP_HOME`, `PYTHONPATH`, `VIRTUAL_ENV`, `NODE_PATH`, `JAVA_HOME`, `DOTNET_ROOT`, `HOME`, `USERPROFILE`) in `sanitizedEnv`.
5. Use `copyFile` in `LinkOrCopyFile` and `detectGoPackageName` in `renderNewFile`.
6. Increase SQLite query limits in `internal/ui/server.go` (`5000` symbols, `1000` changesets).

## 4. Dependencies & Prerequisites
- `internal/store`, `internal/namespace`, `internal/ignore`, `internal/graph`

## 5. Architectural Decision Records (ADRs)
- Follows [ADR-0001](../../project/ADRs/0001-core-language-and-storage.md) and [ADR-0002](../../project/ADRs/0002-mvp-languages-and-plugins.md).
