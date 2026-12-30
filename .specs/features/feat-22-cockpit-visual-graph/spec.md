# Specification: Interactive Visual AST Graph in Cockpit UI (`feat-22-cockpit-visual-graph`)

## Acceptance Criteria (BDD)

### AC-1: `/api/graph` Returns Both Symbols and Dependency Edges
- **Given** a repository with indexed symbols and `calls`/`verifies` edges in `.svcs/svcs.db`
- **When** `GET /api/graph` is requested
- **Then** the JSON response contains both `"symbols"` and `"edges"` arrays with `FromID`, `ToID`, and `Kind`.
- **Sensor**: `go test -v ./internal/ui/...`

### AC-2: Interactive Visual Graph in Cockpit UI
- **Given** `internal/ui/static/index.html`
- **When** the `AST Graph` tab is rendered
- **Then** it provides an interactive `<canvas>` node-link graph visualization with search/language filtering, pan/zoom/drag, and a node detail inspector, plus a toggle to switch to the table view.
- **Sensor**: `go test -count=1 ./internal/ui/...`
