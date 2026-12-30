# Specification: Executable Architectural Invariants, Smart Edges, and Container Sandbox Backend

## 1. User Stories
- **US-1**: As a tech lead, I want `.svcs/invariants.json` rules enforced automatically during `namespace_verify` so that agents cannot violate architectural boundaries or protected contracts.
- **US-2**: As an AI coding agent, I want `imports`-aware call resolution and `implements` edges so that `graph_query` and `impact_analyze` produce accurate dependencies.
- **US-3**: As a security-conscious operator, I want `.svcs/config.json` to support `"sandbox": "docker" | "podman"` with `--network=none` isolation.

## 2. Business Rules & Invariants
- **BR-1 (Executable Invariants)**: If `.svcs/invariants.json` exists, `VerifyNamespace` MUST evaluate `forbidden_edges`, `protected_signatures`, and `require_test_for_exported`, returning `ErrInvariantViolation` when any violation occurs.
- **BR-2 (Import-Boosted & `implements` Edges)**: Go, Python, and TypeScript adapters MUST populate `ParseResult.Imports`; Python and TypeScript MUST emit `implements` edges for class inheritance/implementation; `ResolveTargetSymbol` MUST prefer targets matching caller imports.
- **BR-3 (Container Sandbox)**: When `config.json` sets `"sandbox": "docker"` or `"podman"`, `sandbox` MUST construct `--rm --network=none` container arguments mounting the materialized workspace at `/workspace`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: `invariants.json` blocks forbidden cross-layer call during `namespace_verify`**
  - **Given** `.svcs/invariants.json` forbids `domain/` calling `infra/`
  - **When** an agent patches a `domain/service.go` symbol to call `infra.Save()` and runs `namespace_verify`
  - **Then** `VerifyNamespace` fails with `ErrInvariantViolation` detailing the forbidden edge.
- **AC-2: Import-aware resolution disambiguates homonymous functions**
  - **Given** `pkgA/util.go` and `pkgB/util.go` both define `Format()` and `app/main.go` imports `pkgA`
  - **When** `app/main.go` is indexed
  - **Then** the `calls` edge from `main.go` resolves to `pkgA/util.go`.
- **AC-3: Container sandbox builds `--network=none` command**
  - **Given** `.svcs/config.json` with `"sandbox": "docker"` and `"sandbox_image": "golang:1.26"`
  - **When** `BuildContainerExec` builds the execution command
  - **Then** it produces `docker run --rm --network=none -v <dir>:/workspace -w /workspace golang:1.26 ...`.

### Input & Validation Scenarios
- **AC-4: Invalid `sandbox` mode in `config.json`**
  - **Given** `"sandbox": "invalid-runtime"`
  - **When** `VerifyNamespace` runs
  - **Then** it returns a descriptive error without executing arbitrary commands.

### Edge Cases & Exceptions (Resilience)
- **AC-5: Missing `.svcs/invariants.json` is a no-op**
  - **Given** a repository without `.svcs/invariants.json`
  - **When** `invariants.CheckNamespace` runs
  - **Then** it returns 0 violations and `nil` error.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `sandbox` | `""`, `"host"`, `"docker"`, `"podman"` | `"unknown"` |
| `invariants.json` | Valid JSON rules, absent file | Malformed JSON (returns error) |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Go Tests | `.\scripts\svcs-dev.ps1 -Task test` | 100% pass across all Go packages |
| Go Vet | `go vet ./...` | 0 errors |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | 100% pass |
