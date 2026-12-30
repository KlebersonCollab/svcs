# Specification: Structured ChangeSets & Verification Sandbox (`feat-03-changeset-verification`)

## 1. User Stories
- **US-1**: As an agent, I want `history.why(symbol_id)` to return past `Intent / Constraint`s and `Semantic Diff`s for a symbol, so that I don't accidentally revert a critical invariant.
- **US-2**: As a maintainer, I want every committed `ChangeSet` to carry a `Verification Proof` from an isolated `Ephemeral Workspace` test run, so that main stays green.

## 2. Business Rules & Invariants
- **BR-1**: Every `ChangeSet` MUST contain non-empty `Intent / Constraint`, `Semantic Diff`, and `Verification Proof` blocks; commits without a passing `Verification Proof` (exit code 0) MUST be rejected unless explicitly flagged `--unverified` in dev mode.
- **BR-2**: `Ephemeral Workspace` directories MUST be cleaned up on both success and failure (`defer os.RemoveAll`) with zero leftover files in the host repo.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Scoped Subgraph Test Execution & Verification Proof**
  - **Given** an `Intent Namespace` modifying `CalculateTax` with a `verifies` edge from `TestCalculateTax`
  - **When** commit/verify runs
  - **Then** SVCS materializes an `Ephemeral Workspace`, executes only `TestCalculateTax`, stores a `Verification Proof` with `exit_code: 0` and SHA-256 output digest, and removes the temp workspace.

### Input & Validation Scenarios
- **AC-2: Missing Intent / Constraint Rejected**
  - **Given** an `Intent Namespace` with patched symbols
  - **When** commit is attempted with an empty `Intent / Constraint`
  - **Then** SVCS rejects the commit with `ErrMissingIntent`.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Failing Subgraph Test Blocks Commit & Cleans Workspace**
  - **Given** a patch in `ns_1` that breaks `TestCalculateTax`
  - **When** commit runs
  - **Then** the test runner returns non-zero exit code, the commit is aborted (main graph unchanged), and the `Ephemeral Workspace` is still removed.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `intent.ref` | `["AC-1", "PRD-42"]` | `["", whitespace_only]` |
| `timeout_seconds` | `[5, 30, 120]` | `[0, -1]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Tests | `go test -race ./internal/sandbox/... ./internal/graph/...` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
