# Specification: CoW Namespaces & Semantic Merge (`feat-02-cow-namespaces-merge`)

## 1. User Stories
- **US-1**: As an orchestrator, I want to fork an `Intent Namespace` in `< 5ms` without copying files on disk, so that 10+ agents can work in parallel.
- **US-2**: As an agent, I want `symbol.patch` to validate syntax immediately and `merge.simulate` to catch `Contract Conflict`s before committing, so that broken builds never reach main.

## 2. Business Rules & Invariants
- **BR-1**: Forking an `Intent Namespace` MUST NOT duplicate unchanged `Symbol`s or files on disk (CoW pointer only).
- **BR-2**: Two `Intent Namespace`s editing different `Symbol ID`s within the same file MUST merge without conflict if their `Contract`s remain compatible.
- **BR-3**: If Namespace A alters a `Symbol`'s `Signature` (parameters/return type/arity) and Namespace B introduces or retains a `calls` edge matching the old `Signature`, `merge.simulate` MUST reject the merge with `ErrContractConflict`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Disjoint-Symbol Same-File Parallel Merge**
  - **Given** `service.go` contains `ValidateOrder` (`sym_1`) and `FormatInvoice` (`sym_2`)
  - **When** Namespace A patches `ValidateOrder` body and Namespace B patches `FormatInvoice` body
  - **Then** `merge.simulate(A, B)` reports `conflict: false` and produces a combined overlay containing both patches.

### Input & Validation Scenarios
- **AC-2: Invalid Syntax Rejected at `symbol.patch`**
  - **Given** an active `Intent Namespace` `ns_1`
  - **When** `symbol.patch` is called with syntactically invalid Go/Python code (e.g., missing closing brace)
  - **Then** the patch is rejected immediately with `ErrSyntaxParse` and `ns_1` remains unmodified.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Cross-File Contract Conflict Detection**
  - **Given** Namespace A changes `ValidateOrder(id string) error` to `ValidateOrder(ctx context.Context, id string) error`
  - **And** Namespace B adds a new caller `Checkout()` calling `ValidateOrder("123")`
  - **When** `merge.simulate(A, B)` runs
  - **Then** it returns `conflict: true` with `ContractConflict` detailing `caller: Checkout`, `callee: ValidateOrder`, and the signature mismatch.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `intent_id` | `["feat-auth-01", "agent-a-fix"]` | `["", "invalid/slash", duplicate_id]` |
| `symbol_id` | `["sym_validate_order"]` | `["", "non_existent_sym"]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Tests | `go test -race ./internal/namespace/... ./internal/merge/...` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
