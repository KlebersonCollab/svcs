# Plan: AI-Core Performance Benchmark Suite and Updated Report

## 1. Problem Statement & Motivation
`docs/diagnostics/svcs-gap-audit.html` only measures the legacy 11-tool v0.1 baseline (`feat-27`) and there is no automated Go benchmark suite measuring the new Milestone M8 AI-Core capabilities (`graph_query` `skeleton`/`hybrid` views, FTS5 `graph_search`, `impact_analyze`, and `svcs_exec` Programmatic Tool Calling).

## 2. Scope & Boundaries
- **In Scope**:
  - `tests/integration/ai_core_benchmark_test.go`: Go benchmarks (`BenchmarkAICore_ContextViews`, `BenchmarkAICore_SearchVsGrep`, `BenchmarkAICore_PTCVsSequential`) plus a verification test.
  - Update `docs/diagnostics/svcs-gap-audit.html` with real measured numbers from running the benchmarks against this repository.
- **Out of Scope**:
  - Modifying core engine packages.

## 3. High-Level Approach
Index `internal/` into a temporary SQLite store and measure exact bytes, estimated tokens (`bytes/4`), round-trips, and wall-clock latency for traditional `grep` + `read_file` vs. `graph_query(view="full"|"hybrid"|"skeleton")`, `graph_search`, and `svcs_exec` PTC.

## 4. Dependencies & Prerequisites
- `feat-35` through `feat-38` complete.

## 5. Architectural Decision Records (ADRs)
- None.
