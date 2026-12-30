# Specification: Support Go Test Runner in run-sdd-review.js and Sync ROADMAP.md

## 1. User Stories
- **US-1**: As a developer in a Go repository without `package.json`, I want `run-sdd-review.js` to automatically run the Go test suite (via `scripts/svcs-dev.ps1` on Windows or `go test`), so that SDD verification reports reflect actual test results.

## 2. Business Rules & Invariants
- **BR-1**: When `package.json` defines `scripts.test`, `run-sdd-review.js` MUST continue using `npm test`.
- **BR-2**: When `package.json` is absent (or lacks `scripts.test`) and `go.mod` exists, `run-sdd-review.js` MUST run `scripts/svcs-dev.ps1 -Task test` on Windows (when present) or `go test -count=1 ./...`.
- **BR-3**: `ROADMAP.md` milestones `M1`–`M5` MUST be marked `[x]` to match implemented features `feat-01`–`feat-28`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Go repository passes `run-sdd-review.js`**
  - **Given** a Go repository with `go.mod`, `scripts/svcs-dev.ps1`, and no `package.json`
  - **When** `node .agents/scripts/run-sdd-review.js feat-29-sdd-review-go-and-roadmap` runs
  - **Then** the `Unit & Integration Tests` sensor executes the Go test suite and exits 0 with `Verdict: APPROVED`.

### Input & Validation Scenarios
- **AC-2: `ROADMAP.md` reflects completed M1–M5 milestones**
  - **Given** `.specs/project/ROADMAP.md`
  - **When** audited against completed features `feat-01`–`feat-28`
  - **Then** milestones `M0`–`M5` are all checked `[x]`.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Node.js repositories remain unaffected**
  - **Given** a repository with `package.json` containing `scripts.test`
  - **When** `detectTestCommand()` evaluates the repository
  - **Then** it selects `npm test`.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| Repo manifest | `go.mod` + `scripts/svcs-dev.ps1` (Windows) | `package.json` with `scripts.test` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| SDD Review | `node .agents/scripts/run-sdd-review.js feat-29-sdd-review-go-and-roadmap` | `Verdict: APPROVED`, exit 0 |
| Hook Tests | `node .agents/scripts/svcs-hook.test.js` | 7/7 pass |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | Exit 0 |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
