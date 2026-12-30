# Tasks: Executable Architectural Invariants, Smart Edges, and Container Sandbox Backend

| Status | ID | Type | Description | Target Files | Dependencies | Evidence |
|---|---|---|---|---|---|---|
| [x] | TASK-01 | test | Add failing tests for `invariants.CheckNamespace`, import-boosted `ResolveTargetSymbol` + `implements` edges, and `BuildContainerExec` | `internal/invariants/invariants_test.go`, `internal/graph/smart_edges_test.go`, `internal/sandbox/container_test.go` | None | Tests written & verified |
| [x] | TASK-02 | feat | Implement `internal/invariants/invariants.go` (`forbidden_edges`, `protected_signatures`, `require_test_for_exported`) | `internal/invariants/invariants.go` | TASK-01 | `go test ./internal/invariants` PASS |
| [x] | TASK-03 | feat | Add `ParseResult.Imports` and Python `implements` edges in parser adapters | `internal/parser/parser.go`, `internal/parser/go_adapter.go`, `internal/parser/python_adapter.go` | TASK-01 | `go test ./internal/parser` PASS |
| [x] | TASK-04 | feat | Add TS `Imports`/`implements` edges and import-boosted `ResolveTargetSymbol` | `internal/parser/ts_adapter.go`, `internal/graph/query.go` | TASK-03 | `go test ./internal/graph` (`TestSmartEdges_ImportsDisambiguateAndImplements`) PASS |
| [x] | TASK-05 | feat | Implement `internal/sandbox/container.go` and wire invariants + container runtime into `internal/sandbox/runner.go` | `internal/sandbox/container.go`, `internal/sandbox/runner.go` | TASK-02 | `go test ./internal/sandbox` (`TestBuildContainerExec`) PASS |
| [x] | TASK-06 | review | Run full Go, Node, and Python test suites, `run-sdd-review.js feat-38-invariants-smart-edges-and-container-sandbox`, and update `STATE.md` / `ROADMAP.md` | `.specs/project/STATE.md`, `.specs/project/ROADMAP.md` | TASK-04, TASK-05 | 14/14 Go, 13/13 Node, 3/3 Python PASS |
