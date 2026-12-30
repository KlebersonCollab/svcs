# Project State & Context

## 🏁 Session Status
- **Current Task**: Completed **`feat-16-init-prune-stale-files`** (`svcs init` prunes stale `file_path` entries from `.svcs/svcs.db` on re-run) — `77/77` tasks complete across `feat-01`–`feat-16` (`feat-13` Zig superseded).
- **Progress**: 77/77 tasks complete (100%). All 13 Go packages, Python Plugin SDK tests, `svcs-hook.test.js` (6/6), `.svcs/bin/svcs.exe` build, and `verify-sdd-integrity.js` pass.
- **Next Steps**:
  1. Create initial Git commit (`git add` + `git commit`) when ready.
  2. Run `svcs init` and `svcs serve` to dogfood SVCS on its own repository.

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
