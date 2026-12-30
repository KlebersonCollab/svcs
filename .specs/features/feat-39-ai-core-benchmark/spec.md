# Specification: AI-Core Performance Benchmark Suite and Updated Report

## 1. User Stories
- **US-1**: As a maintainer, I want reproducible Go benchmarks (`BenchmarkAICore_*`) and an updated `docs/diagnostics/svcs-gap-audit.html` so that token savings and round-trip reductions of Milestone M8 are empirically measured.

## 2. Business Rules & Invariants
- **BR-1**: Benchmarks MUST measure real indexed symbols from this repository (`internal/`) and report exact payload byte/token comparisons (`full` vs `hybrid` vs `skeleton` vs raw files, `graph_search` vs file-scan grep, `svcs_exec` 1-call PTC vs sequential MCP calls).

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: `BenchmarkAICore_*` runs and demonstrates measurable token and round-trip savings**
  - **Given** `internal/` indexed into SQLite
  - **When** `go test -run=TestAICoreBenchmarkMetrics -v ./tests/integration` and `go test -bench=BenchmarkAICore ./tests/integration` run
  - **Then** `view="hybrid"` and `view="skeleton"` use fewer bytes than `view="full"` and raw file reads, and `svcs_exec` completes multi-step queries in `1` MCP call.

### Input & Validation Scenarios
- **AC-2: Benchmark handles missing optional files gracefully**
  - **Given** repository root resolution from `tests/integration`
  - **When** indexing runs
  - **Then** unsupported extensions are skipped without failing.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Report HTML reflects real measured metrics**
  - **Given** measured output from `TestAICoreBenchmarkMetrics`
  - **When** `docs/diagnostics/svcs-gap-audit.html` is updated
  - **Then** all reported numbers match the observed command output.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `view` | `"full"`, `"hybrid"`, `"skeleton"` | `""` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Go Tests | `.\scripts\svcs-dev.ps1 -Task test` | 100% pass |
| Benchmark | `go test -bench=BenchmarkAICore ./tests/integration` | Clean exit 0 |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
