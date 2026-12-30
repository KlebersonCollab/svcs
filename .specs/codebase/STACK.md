# Technology Stack (Target Greenfield Architecture)

- **Core Language**: Go 1.23+ (`CGO_ENABLED=1`)
- **AST Parsing**: `go-tree-sitter` (with built-in Go and Python grammars)
- **Storage Engine**: SQLite 3 in WAL mode (`modernc.org/sqlite` or `mattn/go-sqlite3`) stored at `.svcs/svcs.db`
- **Protocol / IPC**:
  - Agent Interface: MCP (`stdio` + `Streamable HTTP`)
  - External Plugins: JSON-RPC 2.0 over `stdio` (Python 3.10+ reference SDK/plugins)
- **Git Interop**: `git` CLI wrapper + `go-git` (where appropriate) for `svcs init` and `svcs sync`
- **Testing & Quality**:
  - Go: `go test ./...`, `golangci-lint`, `go vet ./...`
  - Python plugins: `pytest`, `ruff`
