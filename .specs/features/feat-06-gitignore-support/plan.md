# Plan: Gitignore & Ignore Filter Support (`feat-06-gitignore-support`)

## 1. Problem Statement & Motivation
In standard Git workflows, `git ls-files` and `git add` honor `.gitignore`, but SVCS's non-Git directory walker (`bridge.Init` without `--require-git`) and `sandbox.MaterializeWorkspace` currently walk all directories except `.git` and `.svcs`. Without `.gitignore` (and `.svcsignore`) support, SVCS would index or materialize `node_modules/`, `.venv/`, `__pycache__/`, and build outputs.

## 2. Scope & Boundaries
- **In Scope**:
  - Shared `internal/ignore` package parsing `.gitignore` and `.svcsignore` rules (comments, blank lines, directory trailing `/`, globs, `**`, and `!` negation, plus built-in `.git/` and `.svcs/`).
  - Integration into `internal/bridge/init.go` (`walkRepoFiles`) for non-Git `svcs init`.
  - Integration into `internal/sandbox/materialize.go` (`MaterializeWorkspace`) so ignored paths are skipped during workspace projection.
- **Out of Scope**:
  - Global OS-level `~/.gitignore_global` configuration.

## 3. High-Level Approach
Implement a zero-dependency `Matcher` in `internal/ignore` that compiles `.gitignore` and `.svcsignore` lines into ordered pattern rules evaluated against slash-normalized relative paths, and call `matcher.Match(relPath, isDir)` in both `bridge.walkRepoFiles` and `sandbox.MaterializeWorkspace`.

## 4. Dependencies & Prerequisites
- `feat-03-changeset-verification` (`internal/sandbox`) and `feat-05-git-compatibility-bridge` (`internal/bridge`).

## 5. Architectural Decision Records (ADRs)
- [ADR 0003: Ephemeral Materialized Workspace for Verification Proofs](../../project/ADRs/0003-ephemeral-workspace-verification-sandbox.md)
- [ADR 0004: Modern MCP Transport (stdio + Streamable HTTP) and Git Compatibility Bridge](../../project/ADRs/0004-mcp-streamable-http-and-git-bridge.md)
