# Plan: Polyglot Namespace Patching and Contract Checks

## 1. Problem Statement & Motivation
`internal/namespace/patch.go` only mapped `.go` and `.py` in `languageFromPath`, wrapped only Go snippets in `parseSymbolSnippet`, and matched target symbols solely by `Name` in `PatchSymbol`. Meanwhile, `internal/merge/contract.go` counted Python's leading `self`/`cls` parameter in `signatureParamCount` (causing false-positive contract conflicts), flagged non-callable symbols without `(` as contract conflicts, and returned `nil` in `callSiteArgCounts` for all languages other than Go and Python.

## 2. Scope & Boundaries
- **In Scope**:
  - `internal/namespace/patch.go` & `internal/namespace/namespace_test.go`
  - `internal/merge/contract.go` & `internal/merge/simulate_test.go`
  - `.specs/features/feat-19-polyglot-namespace-and-contracts/` (`plan.md`, `spec.md`, `tasks.md`)
- **Out of Scope**:
  - `cmd/svcs/main.go`, `internal/mcp/`, `internal/bridge/`, `internal/sandbox/`, `internal/ui/`

## 3. High-Level Approach
1. Extend `languageFromPath` to map all 14 supported languages matching `internal/parser/parser.go`.
2. Add language-aware snippet wrappers in `parseSymbolSnippet` (Go `package svcs_patch`, PHP `<?php`, and Java/C# `class SvcsPatch` fallback for bare methods).
3. Resolve target symbols in `PatchSymbol` by matching both `Name` and `Kind` first, falling back to `Name`.
4. Update `signatureParamCount` to exclude leading `self`/`cls` for Python methods and `void` for C/C++, and update `CheckCallerContract` to return `nil` for non-callable symbols (`!hasParams`).
5. Extend `callSiteArgCounts` to parse and extract call-site argument counts for JavaScript, TypeScript, Rust, C, C++, Java, C#, Lua, PHP, and Ruby using Tree-sitter.

## 4. Dependencies & Prerequisites
- `internal/parser` (14 language Tree-sitter adapters)

## 5. Architectural Decision Records (ADRs)
- [ADR-0001](../../project/ADRs/0001-core-language-storage.md): Go + `go-tree-sitter` + SQLite.
