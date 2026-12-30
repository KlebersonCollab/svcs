# Plan: MCP HistoryProvider and Namespace Lifecycle

## 1. Problem Statement & Motivation
1. When the SVCS MCP server is started via `svcs serve` (`cmd/svcs/main.go`), `NewServerWithOptions` is called with `hist == nil`. `history_why` previously only fell back to `s.store.GetChangeSet(ctx, target)`, failing on symbol IDs or symbol names.
2. The MCP tool surface lacked `namespace_list` and `namespace_discard`, preventing agents from inspecting or cleaning up open Intent Namespaces.
3. `graph.CommitChangeSet` persisted the ChangeSet and updated the base store but left the committed namespace open in `namespaces.db`, causing the `PreToolUse` hook to block `git commit`.
4. `graph.BuildChangeSet` silently accepted malformed or `exit_code`-less `VerificationProof` strings when `!opts.AllowUnverified`.

## 2. Scope & Boundaries
- **In Scope**:
  - `internal/mcp/history.go`: `GraphHistoryProvider` implementing `mcp.HistoryProvider` backed by `store.Store` and `.svcs/svcs.db`.
  - `internal/mcp/tools.go`: `namespace_list`, `namespace_discard`, and `history_why` fallback to `GraphHistoryProvider`.
  - `internal/graph/changeset.go`: auto-discard committed namespace in `CommitChangeSet`; strict `VerificationProof` validation in `BuildChangeSet`.
  - Unit and lifecycle tests in `internal/mcp/lifecycle_test.go` and `internal/graph/changeset_test.go`.
- **Out of Scope**:
  - Changes to `cmd/svcs/main.go`, `internal/bridge/`, `internal/merge/`, `internal/sandbox/`, `internal/ui/`, or `internal/store/`.

## 3. High-Level Approach
- Implement `GraphHistoryProvider` to resolve ChangeSet IDs directly via `store.GetChangeSet`, and Symbol IDs/names by resolving candidate symbols via `store.GetSymbol`/`store.FindSymbolsByName` and scanning `changesets` in reverse chronological order.
- Expose `namespace_list` and `namespace_discard` in `defaultTools()` and `callTool()` with `.` alias normalization.
- Update `CommitChangeSet` to call `mgr.Discard(ctx, intentID)` after `base.SaveChangeSet`, and update `BuildChangeSet` to require valid JSON with `"exit_code": 0` (or `exit_code=0` token) when `!opts.AllowUnverified`.

## 4. Dependencies & Prerequisites
- `internal/store`, `internal/namespace`, `internal/graph`, `internal/mcp`.

## 5. Architectural Decision Records (ADRs)
- Follows ADR-0001 (Go + SQLite WAL).
