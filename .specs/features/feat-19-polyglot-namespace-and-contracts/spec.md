# Specification: Polyglot Namespace Patching and Contract Checks

## 1. User Stories
- **US-1**: As a developer using SVCS across polyglot repositories, I want `AddSymbol`, `PatchSymbol`, and `merge.Simulate` contract checks to support all 14 Tree-sitter languages accurately without false positives on Python `self`/`cls` methods or non-callable symbols.

## 2. Business Rules & Invariants
- **BR-1**: `languageFromPath` must map all 14 supported languages (`.go`, `.py`, `.c`/`.h`, `.cpp`/`.cc`/`.cxx`/`.hpp`/`.hh`/`.hxx`, `.rs`, `.js`/`.mjs`/`.cjs`/`.jsx`, `.ts`/`.mts`/`.cts`/`.tsx`, `.lua`, `.java`, `.cs`, `.php`, `.rb`, `.sql`, `.sh`/`.bash`).
- **BR-2**: `PatchSymbol` must prefer matching both `Name` and `Kind`, falling back to `Name` when `Kind` differs.
- **BR-3**: `signatureParamCount` must not count leading `self` or `cls` in Python method signatures, and `CheckCallerContract` must return `nil` for non-callable symbols (no `(` in signature).

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Polyglot AddSymbol and PatchSymbol**
  - **Given** an active Intent Namespace
  - **When** `AddSymbol` or `PatchSymbol` is called with TypeScript, Rust, PHP (with or without `<?php`), Java (bare method or class), or Lua snippets
  - **Then** the symbol is parsed, assigned the correct `Language` and `Kind`, and persisted in the namespace overlay.

### Input & Validation Scenarios
- **AC-2: Python `self`/`cls` & Polyglot Call-Site Contract Verification**
  - **Given** a Python method with `self`/`cls` or a JS/TS/Rust/C/C++/Java/C#/Lua/PHP/Ruby caller
  - **When** `CheckCallerContract` evaluates a signature change
  - **Then** matching call-site argument counts pass with `nil`, and mismatched argument counts return a `ContractConflict`.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Non-Callable Symbols**
  - **Given** a modified struct, interface, class, or table whose signature has no parameter list `(`
  - **When** `CheckCallerContract` evaluates incoming edges
  - **Then** no spurious argument-count `ContractConflict` is returned.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `filePath` | `.go`, `.py`, `.ts`, `.rs`, `.php`, `.java`, `.lua`, etc. | Unknown extension `""` |
| `signature` | `def compute(self, x: int)`, `type User struct { ... }` | Mismatched arg count at call site |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Tests | `$env:CGO_ENABLED="1"; $env:CC="zig cc"; go test -v -count=1 ./internal/namespace/... ./internal/merge/...` | 100% pass |
| Spec Drift | `node .agents/scripts/check-spec-drift.js` | 0 drifting files |
