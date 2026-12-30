# Plan: CoW Namespaces & Semantic Merge (`feat-02-cow-namespaces-merge`)

## 1. Problem Statement & Motivation
Running 10+ parallel agents on disk using Git worktrees creates heavy I/O, lockfile contention, and false line-level conflicts when two agents edit different symbols in the same file. Conversely, Git silently merges breaking cross-file signature changes. SVCS solves this with Copy-on-Write (CoW) `Intent Namespace`s and semantic `merge.simulate`.

## 2. Scope & Boundaries
- **In Scope**:
  - `Intent Namespace` lifecycle (`namespace.fork`, `namespace.list`, `namespace.discard`) backed by SQLite CoW overlay rows.
  - `symbol.patch(symbol_id, new_ast)` with immediate Tree-sitter syntax validation.
  - Optimistic Contract Locking allowing concurrent edits to disjoint `Symbol`s in the same file.
  - `merge.simulate(ns_a, ns_b)` detecting `Contract Conflict`s and same-symbol collisions.
- **Out of Scope**:
  - Executing test suites inside an `Ephemeral Workspace` (covered in `feat-03`).

## 3. High-Level Approach
Each `Intent Namespace` points to a base `ChangeSet` and records only delta `Symbol`s and `Dependency Edge`s in an overlay table. `merge.simulate` computes the symmetric diff of two overlays: disjoint symbols in the same file merge cleanly, while `Signature` changes with stale incoming `calls`/`implements` edges fail with a structured `Contract Conflict`.

## 4. Dependencies & Prerequisites
- `feat-01-ast-graph-store` (`internal/store`, `internal/parser`, `internal/graph`).

## 5. Architectural Decision Records (ADRs)
- [ADR 0001: Go Core with go-tree-sitter and SQLite (WAL) Storage](../../project/ADRs/0001-go-treesitter-sqlite-core.md)
