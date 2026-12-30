# Specification: Polyglot Sandbox Runner and Config Wiring

## 1. User Stories
- **US-1**: As a polyglot developer using SVCS, I want sandbox verification to detect `Kind == "test"` symbols, honor `.svcs/config.json`, dispatch ecosystem-appropriate test runners, and isolate `SourceDir` from mutations.
- **US-2**: As a Cockpit UI user, I want `/api/graph` and `/api/changesets` to return up to 5000 symbols and 1000 changesets.

## 2. Business Rules & Invariants
- **BR-1**: `isTestSymbol` matches `sym.Kind == "test"` in addition to `Test` and `test_` name prefixes.
- **BR-2**: `.svcs/config.json` in `SourceDir` is optional; when present, `go_test_cmd`, `python_test_cmd`, and `verification_timeout_seconds` are honored unless overridden by explicit `VerifyOptions.TimeoutSeconds > 0`.
- **BR-3**: Non-Go/non-Python test symbols must dispatch to their respective ecosystem runner (`cargo test`, `npm test`, `dotnet test`, `mvn test`/`gradle test`) rather than falling back to `go test`.
- **BR-4**: `LinkOrCopyFile` must not mutate `SourceDir` via shared hardlink inodes.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Kind-based test detection & polyglot dispatch**
  - **Given** a symbol with `Kind == "test"` and `Language == "rust"` verifying a modified symbol
  - **When** `FindAffectedTests` and `VerifyNamespace` run
  - **Then** the test is discovered and dispatched to `cargo test` instead of `go test`
- **AC-2: Repo config wiring & UI limits**
  - **Given** `.svcs/config.json` with custom `go_test_cmd` and `verification_timeout_seconds`, and a store with 550 symbols
  - **When** `VerifyNamespace` and `GET /api/graph` execute
  - **Then** the configured test command runs and all 550 symbols are returned

### Input & Validation Scenarios
- **AC-3: Invalid timeout**
  - **Given** `VerifyOptions.TimeoutSeconds < 0`
  - **When** `VerifyNamespace` is called
  - **Then** it returns `ErrInvalidTimeout`

### Edge Cases & Exceptions (Resilience)
- **AC-4: Missing `.svcs/config.json` or unknown ecosystem**
  - **Given** no `.svcs/config.json` or an unknown language with no manifest
  - **When** `VerifyNamespace` runs
  - **Then** defaults apply cleanly and unknown ecosystems fail with a descriptive unsupported-ecosystem error

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `sym.Kind` | `"test"` | `""`, `"function"` |
| `TimeoutSeconds` | `0` (uses config/30s), `> 0` | `< 0` (`ErrInvalidTimeout`) |
| `readAllSymbols` limit | `<= 5000` | `> 5000` truncated to 5000 |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Tests | `$env:CGO_ENABLED="1"; $env:CC="zig cc"; go test -v -count=1 ./internal/sandbox/... ./internal/ui/...` | 100% pass |
