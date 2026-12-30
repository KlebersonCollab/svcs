# Implementation Plan: Interactive Visual AST Graph in Cockpit UI (`feat-22-cockpit-visual-graph`)

## 1. Problem Statement & Motivation
Currently, the Cockpit UI's `AST Graph` tab (`internal/ui/static/index.html`) only renders a flat HTML table of symbols, and `/api/graph` (`internal/ui/server.go`) omits dependency edges. Users expect an interactive visual graph showing symbols as nodes and `calls`/`verifies` edges as directed links.

## 2. Proposed Solution
1. Extend `handleGraph` in `internal/ui/server.go` with `readAllEdges` so `/api/graph` returns `{"symbols": [...], "edges": [...]}`.
2. Upgrade `internal/ui/static/index.html` with a zero-dependency interactive HTML5 `<canvas>` force-directed AST Graph view alongside the table view:
   - Search box, language filter, and node limit/focus filter (clicking a symbol centers on its 1-hop/2-hop neighborhood or shows all filtered nodes).
   - Pan, zoom, drag nodes, color-coded nodes by symbol `Kind` (`function`, `method`, `struct`/`class`, `test`, etc.), directed arrows (`calls` vs `verifies`).
   - Node inspector sidebar displaying signature, file/line range, callers, and callees.
3. Add `TestCockpitGraphReturnsEdges` in `internal/ui/server_test.go`.

## 3. Scope & File Boundaries
- `internal/ui/server.go`
- `internal/ui/server_test.go`
- `internal/ui/static/index.html`
- `.specs/project/STATE.md`
