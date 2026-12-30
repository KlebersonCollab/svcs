# Tasks: AI-Core Performance Benchmark Suite and Updated Report

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add `BenchmarkAICore_*` and `TestAICoreBenchmarkMetrics` measuring context views, FTS5 search, and `svcs_exec` PTC | `tests/integration/ai_core_benchmark_test.go` | None | `go test -v -run=TestAICoreBenchmarkMetrics -bench=BenchmarkAICore ./tests/integration` PASS |
| [x] | TASK-02 | docs | Update `docs/diagnostics/svcs-gap-audit.html` with real measured Milestone M8 metrics | `docs/diagnostics/svcs-gap-audit.html` | TASK-01 | Updated with M8 metrics (-86.1% hybrid, -92.1% skeleton, 0.19ms FTS5, 0.72ms PTC) |
| [x] | TASK-03 | review | Run full Go test suite, `run-sdd-review.js feat-39-ai-core-benchmark`, and update `STATE.md` | `.specs/project/STATE.md` | TASK-02 | Verified in SDD review |
