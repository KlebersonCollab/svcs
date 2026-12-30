# Plan: Git Compatibility Bridge (`feat-05-git-compatibility-bridge`)

## 1. Problem Statement & Motivation
Engineering teams will not abandon GitHub, GitLab, or Azure DevOps overnight. To make SVCS immediately adoptable, it must act as a high-speed local AI-core while synchronizing bidirectionally with standard Git repositories via `svcs init` and `svcs sync`.

## 2. Scope & Boundaries
- **In Scope**:
  - `svcs init`: Ingest an existing Git repository's `HEAD` (and tracked Go/Python files) into `.svcs/svcs.db`, indexing all `Symbol`s and `Dependency Edge`s.
  - `svcs sync`: Project verified SVCS `ChangeSet`s back to structured Git commits with formatted `Semantic Diff` + `Verification Proof` in the commit/PR body, and ingest external Git pull/merge updates back into the `AST Graph`.
  - End-to-end multi-agent integration benchmark (`tests/integration/`).
- **Out of Scope**:
  - Hosting a native SVCS remote server (Git remotes remain the distribution transport in v0.1).

## 3. High-Level Approach
`svcs init` walks `git ls-files`, builds the initial `AST Graph` baseline, and records the base Git commit SHA. `svcs sync` renders verified SVCS `ChangeSet`s to the working tree, creates structured Git commits with trailers/body (`Intent`, `Semantic Diff`, `Verification Proof`), and detects if upstream Git `HEAD` moved so external changes are incrementally re-indexed.

## 4. Dependencies & Prerequisites
- `feat-01` through `feat-04`.
- `git` binary available in `PATH`.

## 5. Architectural Decision Records (ADRs)
- [ADR 0004: Modern MCP Transport (stdio + Streamable HTTP) and Git Compatibility Bridge](../../project/ADRs/0004-mcp-streamable-http-and-git-bridge.md)
