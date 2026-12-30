# Project State & Context

## 🏁 Session Status
- **Current Task**: Completed **Remediation Phases 1–4** (`feat-17` MCP History/Namespace Lifecycle, `feat-18` Bridge Sync/Init Safety, `feat-19` Polyglot Namespaces/Contracts, `feat-20` Polyglot Sandbox/Config/UI).
- **Progress**: All 20 features (`feat-00`–`feat-20`, with `feat-13` Zig superseded) complete. Full Go suite (13/13 packages), Node hook tests (6/6), Python SDK tests (3/3), `.svcs/bin/svcs.exe` build, and SDD integrity pass.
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
