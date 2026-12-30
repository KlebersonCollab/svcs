# Plan: Executable Architectural Invariants, Smart Edges, and Container Sandbox Backend

## 1. Problem Statement & Motivation
1. Agents can accidentally introduce forbidden cross-layer dependencies or break protected public signatures because architectural rules are prose-only rather than executable.
2. Call-edge disambiguation currently ignores file `imports` and `implements` relationships, causing false-positive edges for homonymous methods.
3. Verification runs directly on the host OS without an optional containerized (`docker` / `podman`) isolation backend.

## 2. Scope & Boundaries
- **In Scope**:
  - `internal/invariants` package loading `.svcs/invariants.json` (`forbidden_edges`, `protected_signatures`, `require_test_for_exported`) and enforcing it inside `sandbox.VerifyNamespace`.
  - `ParseResult.Imports` + `implements` edge extraction in Go, Python, and TypeScript adapters, plus import-boosted `ResolveTargetSymbol` in `internal/graph/query.go`.
  - Pluggable `docker` / `podman` container command builder & runner in `internal/sandbox/container.go` configured via `.svcs/config.json` (`sandbox`, `sandbox_image`).
- **Out of Scope**:
  - Remote distributed SVCS server / team graph sync (v0.2+).

## 3. High-Level Approach
- Parse `.svcs/invariants.json` when present in `SourceDir` during `VerifyNamespace` and fail verification with structured violation details if any rule is breached.
- Extract `imports` in Go/Python/TS adapters to disambiguate homonymous targets in `graph.IndexFile`, and emit `EdgeImplements` in Python/TS class inheritance.
- Build `--network=none` container invocations in `internal/sandbox/container.go` when `sandbox` is `"docker"` or `"podman"`.

## 4. Dependencies & Prerequisites
- `feat-35`, `feat-36`, and `feat-37` complete.

## 5. Architectural Decision Records (ADRs)
- Extends ADR-0003 (Ephemeral Materialized Workspace) with optional container isolation.
