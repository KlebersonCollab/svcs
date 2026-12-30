# Plan: MCP Verify & Commit Lifecycle (`feat-08-mcp-verify-and-commit`)

## 1. Problem Statement & Motivation
Currently, the SVCS `MCP Daemon` exposes `graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, and `history.why`, while `sandbox.VerifyNamespace` and `graph.CommitChangeSet` are only callable from Go code. Exposing `namespace.verify` and `namespace.commit` over MCP closes the autonomous multi-agent loop (`fork -> patch -> simulate -> verify -> commit`) without leaving the protocol.

## 2. Scope & Boundaries
- **In Scope**:
  - `namespace.verify` MCP tool invoking `sandbox.VerifyNamespace` and returning a structured `VerificationProof` JSON payload.
  - `namespace.commit` MCP tool invoking `graph.BuildChangeSet` + `graph.CommitChangeSet` and discarding/finalizing the namespace overlay.
  - Updating `defaultMCPTools` in `internal/ui/server.go` and passing `--repo-dir` in `cmd/svcs/main.go`.
- **Out of Scope**:
  - Automatic `git push` to remote origins (remains an explicit user/CLI `svcs sync` step).

## 3. High-Level Approach
Add `ServerOptions` (with `RepoDir`) to `internal/mcp/server.go`, register `namespace.verify` and `namespace.commit` in `internal/mcp/tools.go`, and wire `RepoDir` from `svcs serve`.

## 4. Dependencies & Prerequisites
- `feat-03-changeset-verification`, `feat-04-mcp-daemon-and-plugins`, `feat-07-svcs-cockpit-ui`.

## 5. Architectural Decision Records (ADRs)
- [ADR 0003: Ephemeral Materialized Workspace for Verification Proofs](../../project/ADRs/0003-ephemeral-workspace-verification-sandbox.md)
- [ADR 0004: Modern MCP Transport (stdio + Streamable HTTP) and Git Compatibility Bridge](../../project/ADRs/0004-mcp-streamable-http-and-git-bridge.md)
