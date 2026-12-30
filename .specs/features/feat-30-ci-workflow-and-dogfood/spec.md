# Specification: GitHub Actions CI Workflow and Dogfooding

## 1. User Stories
- **US-1**: As a maintainer, I want GitHub Actions CI to automatically build and test Go (with CGO), Node.js scripts, Python SDK, and SDD integrity on every push and PR, so that regressions are caught before merge.

## 2. Business Rules & Invariants
- **BR-1**: The `go-test` job MUST set `CGO_ENABLED: 1` and run on both `ubuntu-latest` and `windows-latest`.
- **BR-2**: Workflow permissions MUST follow least-privilege (`contents: read`).
- **BR-3**: After committing changes, `.\.svcs\bin\svcs.exe sync` MUST be executed so the local SVCS `AST Graph` remains in sync with `HEAD`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Go CGO Matrix Build & Test**
  - **Given** `.github/workflows/ci.yml` is triggered on `push` or `pull_request`
  - **When** the `go-test` job executes on `ubuntu-latest` and `windows-latest`
  - **Then** it checks out the repository, sets up Go from `go.mod`, sets `CGO_ENABLED=1`, runs `go test -count=1 ./...`, and builds `./cmd/svcs`.

- **AC-2: Node.js, Python SDK, and SDD Integrity Checks**
  - **Given** `.github/workflows/ci.yml` is triggered
  - **When** the `scripts-and-sdk` job executes
  - **Then** it runs `node --test` on `.agents/scripts/*.test.js`, `python -m unittest discover -s plugins/python-sdk -p "test_*.py"`, and `node .agents/scripts/verify-sdd-integrity.js`.

### Input & Validation Scenarios
- **AC-3: Workflow Structure Validation**
  - **Given** `.agents/scripts/ci-workflow.test.js` runs
  - **When** it inspects `.github/workflows/ci.yml`
  - **Then** it verifies `permissions: contents: read`, `on: push/pull_request`, `CGO_ENABLED: "1"`, `ubuntu-latest`, `windows-latest`, and all required test commands.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `os` matrix | `["ubuntu-latest", "windows-latest"]` | Missing OS or missing `CGO_ENABLED` |
| `branches` | `["master", "main", "develop"]` | Empty trigger list |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Go Tests & Build | `.\scripts\svcs-dev.ps1 -Task all` | Exit 0 (all packages pass) |
| Node Tests | `node --test .agents/scripts/svcs-hook.test.js .agents/scripts/run-sdd-review.test.js .agents/scripts/ci-workflow.test.js` | 100% pass |
| Python SDK Tests | `python -m unittest discover -s plugins/python-sdk -p "test_*.py"` | 100% pass |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | Exit 0 |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
