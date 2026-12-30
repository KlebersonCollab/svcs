# Specification: Fix Go type_declaration Body Extraction and Scoped Sync Rendering

## 1. User Stories
- **US-1**: As a Go developer using SVCS, I want `svcs sync` to preserve `type` keywords in Go struct/interface/type declarations and only touch files modified by the synced `ChangeSet`, so that syncing never corrupts unrelated or `type`-containing Go files.

## 2. Business Rules & Invariants
- **BR-1**: Standalone Go `type <Name> ...` declarations (`type_declaration` where `type_spec.StartPoint().Row == type_declaration.StartPoint().Row`) MUST include the `type ` keyword in `Symbol.Body`.
- **BR-2**: Grouped Go `type ( ... )` blocks where `type_spec.StartPoint().Row > type_declaration.StartPoint().Row` MUST NOT prepend an extra `type ` keyword inside the parenthesized block.
- **BR-3**: `svcs sync` MUST only render to disk the files present in the synced `ChangeSet`'s `SemanticDiff` (when `SemanticDiff` lists changed files), leaving unrelated repository files untouched on disk.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Standalone Go `type` declaration round-trips cleanly**
  - **Given** a Go source file containing `type Matcher struct { rules []rule }`
  - **When** `parseGo` extracts symbols and `spliceFileSymbols` / `svcs sync` renders the symbol back to disk
  - **Then** the resulting file retains `type Matcher struct { rules []rule }` and compiles cleanly with `go test`.

- **AC-2: Scoped `sync` rendering leaves untouched files unmodified**
  - **Given** a repository with multiple Go files indexed in `.svcs/svcs.db` and a `ChangeSet` whose `SemanticDiff` modifies only `a.go`
  - **When** `svcs sync` projects that `ChangeSet`
  - **Then** only `a.go` is rewritten on disk, and unrelated files (such as `b.go`) are not rewritten.

### Input & Validation Scenarios
- **AC-3: Grouped Go `type ( ... )` declarations are preserved**
  - **Given** a Go source file containing a grouped `type ( A int; B string )` block
  - **When** `parseGo` extracts `A` and `B` and `spliceFileSymbols` renders them back
  - **Then** neither `A` nor `B` inside the `type ( ... )` block is prefixed with a duplicate `type ` keyword.

### Edge Cases & Exceptions (Resilience)
- **AC-4: Fallback when `SemanticDiff` has no explicit file list**
  - **Given** a `ChangeSet` with empty or unparseable `SemanticDiff` changes
  - **When** `svcs sync` runs
  - **Then** `renderStoreFilesToDisk` falls back safely without crashing or corrupting `type` declarations.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| Go `type_declaration` | `type Rule struct { ... }`, `type Kind string`, `type Store interface { ... }` | Grouped `type (\n A int\n B string\n)` |
| `SemanticDiff.changes` | `[{"file_path":"a.go","change_type":"modified"}]` | `[]` or malformed JSON |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Go Build & Tests | `.\scripts\svcs-dev.ps1 -Task all` | Exit 0, 100% pass |
| Hook Tests | `node .agents/scripts/svcs-hook.test.js` | 7/7 pass |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | Exit 0 |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
