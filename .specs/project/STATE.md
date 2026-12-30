# Project State & Context

## 🏁 Session Status
- **Current Task**: Completed **`feat-31-cli-status-query-verify`**, **`feat-32-git-history-backfill`**, and **`feat-33-sync-hooks-template-and-docs`**.
- **Progress**: `feat-00`–`feat-33` (`feat-13` Zig superseded) complete. `.\scripts\svcs-dev.ps1 -Task test` (13/13 Go packages), Node tests (13/13: `svcs-hook.test.js`, `run-sdd-review.test.js`, `ci-workflow.test.js`), and Python SDK (3/3) pass.
- **Next Steps**:
  1. Dogfood SVCS (`namespace_fork` → `symbol_patch` → `namespace_verify` → `namespace_commit` → `.\.svcs\bin\svcs.exe sync`) on subsequent edits.
  2. Plan v0.2 milestones (containerized verification sandbox, distributed remote graph sync).

## 💡 Decisions Log
- **2026-12-29 - Core Language & Storage (ADR-0001)**: Selected Go + `go-tree-sitter` + SQLite (WAL) over Rust or Node.js for fast iteration, single-binary distribution, and reliable local ACID content-addressed storage.
- **2026-12-29 - MVP Languages & Plugins (ADR-0002)**: Selected Go + Python for MVP AST adapters, with a JSON-RPC stdio external plugin protocol so plugins can be written in Python while keeping the core in Go.
- **2026-12-29 - Verification Sandbox (ADR-0003)**: Selected Ephemeral Materialized Workspace + OS process runner scoped by `verifies` edges for MVP speed without requiring Docker.
- **2026-12-29 - MCP Transport & Git Bridge (ADR-0004)**: Selected `stdio` + `Streamable HTTP` (modern MCP spec, replacing legacy HTTP+SSE) and bidirectional `svcs init` / `svcs sync` Git bridge for MVP.

## 🚧 Active Blockers
- None.

## ❄️ Deferred Ideas / Icebox
- Containerized (Docker/Podman) verification sandbox — deferred to v0.2.
- Distributed remote SVCS graph server — deferred to v0.2+.

## ⚠️ Known Technical Debts
- None (greenfield project).
