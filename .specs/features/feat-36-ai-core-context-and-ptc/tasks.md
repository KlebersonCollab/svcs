# Tasks: AI-Core Context Views, FTS5 Search, Impact Analysis, and Programmatic Tool Calling

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add failing tests for `graph_query` views/token budgets, FTS5 `graph_search`, `impact_analyze`, and `svcs_exec` PTC (including timeout and recursion guard) | `internal/graph/query_test.go`, `internal/graph/impact_test.go`, `internal/mcp/ptc_test.go` | None | Tests written & verified |
| [x] | TASK-02 | feat | Implement `QueryWithOptions` (`view`, `direction`, `edge_kinds`, `max_tokens`) in `internal/graph/query.go` | `internal/graph/query.go` | TASK-01 | `go test ./internal/graph` PASS |
| [x] | TASK-03 | feat | Add FTS5 tables (`symbols_fts`, `changesets_fts`) + `SearchGraph` in `internal/store/sqlite.go`, `internal/store/store.go`, and `internal/graph/search.go` | `internal/store/store.go`, `internal/store/sqlite.go`, `internal/graph/search.go` | TASK-01 | `go test ./internal/store ./internal/graph` PASS |
| [x] | TASK-04 | feat | Implement `AnalyzeImpact` in `internal/graph/impact.go` | `internal/graph/impact.go` | TASK-01 | `go test ./internal/graph` (`TestAnalyzeImpact_And_SearchGraph`) PASS |
| [x] | TASK-05 | feat | Implement `svcs_exec` PTC runtime (`internal/mcp/ptc.go`) and wire `graph_query` options, `graph_search`, `impact_analyze`, and `svcs_exec` into `internal/mcp/tools.go` | `internal/mcp/ptc.go`, `internal/mcp/tools.go` | TASK-02, TASK-03, TASK-04 | `go test ./internal/mcp` (`TestMCPSvcsExec_ProgrammaticToolCallingAndGuards`) PASS |
| [x] | TASK-06 | review | Run full Go, Node, and Python test suites, `run-sdd-review.js feat-36-ai-core-context-and-ptc`, and update `STATE.md` / `ROADMAP.md` | `.specs/project/STATE.md`, `.specs/project/ROADMAP.md` | TASK-05 | 13/13 Go packages PASS |
