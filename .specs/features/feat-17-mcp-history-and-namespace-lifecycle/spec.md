# Specification: MCP HistoryProvider and Namespace Lifecycle

## 1. User Stories
- **US-1**: As an AI agent using SVCS MCP, I want `history_why` to resolve ChangeSet IDs, Symbol IDs, and Symbol Names without external wiring, so I can inspect causal intent and verification proofs for any target.
- **US-2**: As an AI agent, I want `namespace_list` and `namespace_discard` MCP tools, so I can inspect and clean up open Intent Namespaces.
- **US-3**: As a developer, I want `CommitChangeSet` to automatically close the committed namespace and `BuildChangeSet` to strictly validate `VerificationProof`, so committed namespaces never block `git commit` and unverified/malformed proofs are rejected.

## 2. Business Rules & Invariants
- **BR-1**: `GraphHistoryProvider.Why(ctx, target)` resolves ChangeSet IDs directly and Symbol IDs/names to matching `[]store.ChangeSet` entries in reverse chronological order.
- **BR-2**: `namespace_list` and `namespace_discard` support both `_` and `.` tool name variants via `callTool` normalization.
- **BR-3**: `CommitChangeSet` discards `intentID` via `mgr.Discard(ctx, intentID)` upon successful `SaveChangeSet`.
- **BR-4**: `BuildChangeSet` with `!opts.AllowUnverified` rejects empty, non-JSON (without `exit_code=0` token), missing `exit_code`, or non-zero `exit_code` proofs with `ErrMissingVerificationProof` or `ErrVerificationFailed`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: History resolution and namespace lifecycle**
  - **Given** a repo with indexed symbols and committed ChangeSets
  - **When** `history_why` is called with a ChangeSet ID, Symbol ID, or Symbol Name
  - **Then** matching `[]store.ChangeSet` records are returned; and after `namespace_commit`, `namespace_list` no longer contains the committed namespace.

### Input & Validation Scenarios
- **AC-2: Invalid inputs rejected**
  - **Given** missing `intent_id` on `namespace_discard` or malformed/failing `VerificationProof` on `BuildChangeSet`
  - **When** the operation is invoked
  - **Then** `namespace_discard` returns `-32602` and `BuildChangeSet` returns `ErrVerificationFailed`.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Missing namespace or unknown history target**
  - **Given** a non-existent `intent_id` for `namespace_discard` or an unknown symbol for `history_why`
  - **When** the tool is called
  - **Then** `namespace_discard` returns `IsError: true` and `history_why` returns an empty JSON array `[]`.

## 4. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Tests | `go test -v -count=1 ./internal/mcp/... ./internal/graph/...` | 100% pass |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | Exit 0 |
