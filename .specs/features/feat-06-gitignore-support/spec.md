# Specification: Gitignore & Ignore Filter Support (`feat-06-gitignore-support`)

## 1. User Stories
- **US-1**: As a developer, I want SVCS to honor `.gitignore` and `.svcsignore` during non-Git indexing and `Ephemeral Workspace` materialization, so that caches and dependency folders are never indexed or copied.

## 2. Business Rules & Invariants
- **BR-1**: `.git/` and `.svcs/` MUST always be ignored regardless of `.gitignore` contents.
- **BR-2**: Rule evaluation MUST follow last-match-wins semantics, supporting `#` comments, trailing `/` for directories, `*` / `**` globs, and `!` negation.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: `.gitignore` & `.svcsignore` Filtering in Non-Git `svcs init` and Sandbox**
  - **Given** a directory containing `.gitignore` (`__pycache__/`, `*.pyc`, `dist/`, `!dist/keep.go`) and `.svcsignore` (`fixtures/`)
  - **When** `bridge.Init` (non-Git mode) and `sandbox.MaterializeWorkspace` run
  - **Then** `__pycache__/mod.py`, `app.pyc`, and `fixtures/sample.go` are skipped, while `dist/keep.go` and normal source files are included.

### Input & Validation Scenarios
- **AC-2: Missing or Empty `.gitignore` Handled Gracefully**
  - **Given** a repository with no `.gitignore` and no `.svcsignore`
  - **When** `ignore.LoadFromDir` is called
  - **Then** it returns a valid `Matcher` with exit/error `nil` that still ignores `.git/` and `.svcs/`.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Negation Re-Includes Specific File Under Ignored Pattern**
  - **Given** `.gitignore` contains `*.tmp` followed by `!keep.tmp`
  - **When** `matcher.Match("keep.tmp", false)` and `matcher.Match("drop.tmp", false)` are evaluated
  - **Then** `keep.tmp` returns `false` (not ignored) and `drop.tmp` returns `true` (ignored).

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `relPath` | `["main.go", "dist/keep.go"]` | `["", ".", ".git/config", ".svcs/svcs.db"]` |
| `pattern` | `["*.pyc", "node_modules/", "!keep.tmp"]` | `["", "# comment", "   "]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Tests | `go test -count=1 ./internal/ignore/... ./internal/bridge/... ./internal/sandbox/...` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
