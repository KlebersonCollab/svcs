# Project State & Context

## 🏁 Session Status
- **Current Task**: Completed **`feat-28-fix-go-type-sync`** (restored 21 Go files corrupted by `c4ff25f`, fixed `extractGoType` in `internal/parser/go_adapter.go` to preserve `type ` on standalone declarations, and scoped `renderStoreFilesToDisk` in `internal/bridge/sync.go` to changed files in `SemanticDiff`).
- **Progress**: `feat-00`–`feat-28` (`feat-13` Zig superseded) complete. `.\scripts\svcs-dev.ps1 -Task all` (13/13 Go packages), `svcs-hook.test.js` (7/7), and SDD integrity pass.
- **Next Steps**:
  1. Dogfood SVCS (`namespace_fork` → `symbol_patch` → `namespace_verify` → `namespace_commit` → `.\.svcs\bin\svcs.exe sync`) on subsequent edits.

## 💡 Decisions Log
- **2026-12-29 - Core Language & Storage (ADR-0001)**: Selected Go + `go-tree-sitter` + SQLite (WAL) over Rust or Node.js for fast iteration, single-binary distribution, and reliable local ACID content-addressed storage.
- **2026-12-29 - MVP Languages & Plugins (ADR-0002)**: Selected Go + Python for MVP AST adapters, with a JSON-RPC stdio external plugin protocol so plugins can be written in Python while keeping the core in Go.
- **2026-12-29 - Verification Sandbox (ADR-0003)**: Selected Ephemeral Materialized Workspace + OS process runner scoped by `verifies` edges for MVP speed without requiring Docker.
- **2026-12-29 - MCP Transport & Git Bridge (ADR-0004)**: Selected `stdio` + `Streamable HTTP` (modern MCP spec, replacing legacy HTTP+SSE) and bidirectional `svcs init` / `svcs sync` Git bridge for MVP.

## 🚧 Active Blockers
- None. (Note: Before implementing `feat-04-mcp-daemon-and-plugins`, verify the exact `Streamable HTTP` MCP specification details via web/docs lookup.)

## ❄️ Deferred Ideas / Icebox
- Containerized (Docker/Podman) verification sandbox — deferred to v0.2.
- TypeScript/Rust/Java Tree-sitter adapters — deferred to v0.2 (via plugin or native adapter).
- Distributed remote SVCS graph server — deferred to v0.2+.

## ⚠️ Known Technical Debts
- None (greenfield project).
