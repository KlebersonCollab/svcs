# Specification: MCP Verify & Commit Lifecycle (`feat-08-mcp-verify-and-commit`)

## 1. User Stories
- **US-1**: As an AI coding agent, I want to call `namespace.verify` and `namespace.commit` over MCP, so that I can verify my `Intent Namespace` in an isolated sandbox and commit a 3-block `ChangeSet` directly.

## 2. Business Rules & Invariants
- **BR-1**: `namespace.commit` MUST reject commits with empty `intent` (`-32602` / `ErrMissingIntent`) or missing/failing `verification_proof` unless `allow_unverified: true` is explicitly passed.
- **BR-2**: `namespace.verify` MUST execute inside an `Ephemeral Workspace` and remove temporary directories on both pass and fail.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: End-to-End `namespace.verify` & `namespace.commit` Over MCP**
  - **Given** a repository with a Go function `CalculateTax` and `TestCalculateTax` (`verifies` edge) and an `Intent Namespace` `intent-mcp` patching `CalculateTax`
  - **When** `tools/call` invokes `namespace.verify` and then `namespace.commit` with the returned proof
  - **Then** `namespace.verify` returns `exit_code: 0` with a 64-char `output_sha256`, and `namespace.commit` persists the `ChangeSet` in `Store` and updates `CalculateTax` in the main graph.

### Input & Validation Scenarios
- **AC-2: Missing `intent_id` or `intent` Rejected**
  - **Given** an initialized MCP server
  - **When** `namespace.verify` is called without `intent_id` or `namespace.commit` is called without `intent`
  - **Then** the server returns JSON-RPC error `-32602` (Invalid params).

### Edge Cases & Exceptions (Resilience)
- **AC-3: Failing Verification Proof Blocks `namespace.commit`**
  - **Given** a `verification_proof` JSON with `exit_code: 1`
  - **When** `namespace.commit` is called with `allow_unverified: false`
  - **Then** the server returns a tool error (`ErrVerificationFailed`) and leaves the main `AST Graph` unmodified.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `intent_id` | `["intent-mcp", "feat-08"]` | `["", "unknown-ns"]` |
| `timeout_seconds` | `[10, 30]` | `[0, -1]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Tests | `go test -count=1 ./internal/mcp/... ./internal/ui/... ./cmd/svcs/...` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
