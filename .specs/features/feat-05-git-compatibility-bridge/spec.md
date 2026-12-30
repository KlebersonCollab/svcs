# Specification: Git Compatibility Bridge (`feat-05-git-compatibility-bridge`)

## 1. User Stories
- **US-1**: As a developer, I want to run `svcs init` in an existing Git repo, so that my team can use SVCS with AI agents immediately without migrating off GitHub.
- **US-2**: As a reviewer, I want `svcs sync` to generate structured Git commits containing the `Semantic Diff` and `Verification Proof` in the commit message, so that PR reviews are faster and auditable.

## 2. Business Rules & Invariants
- **BR-1**: `svcs init` MUST automatically ensure `.svcs/` is ignored (via `.gitignore` or `.git/info/exclude`) so SVCS database files are never accidentally committed to Git.
- **BR-2**: `svcs sync` MUST refuse to project unverified `ChangeSet`s unless explicitly overridden, and MUST re-index external Git commits if `HEAD` diverged from SVCS's last synced SHA.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: `svcs init` & `svcs sync` Round-Trip**
  - **Given** a standard Git repository with Go and Python files
  - **When** `svcs init` runs, an agent commits a verified `ChangeSet` in SVCS, and `svcs sync` runs
  - **Then** `git log -1` shows a structured commit containing the `Intent`, `Semantic Diff`, and `Verification Proof` digest, and `git status --porcelain` is empty.

### Input & Validation Scenarios
- **AC-2: Non-Git Directory Rejected**
  - **Given** a directory without a `.git` repository
  - **When** `svcs init --require-git` is executed
  - **Then** SVCS exits with `ErrNotAGitRepo` and makes zero filesystem changes.

### Edge Cases & Exceptions (Resilience)
- **AC-3: External Git Commit Ingested Before Sync**
  - **Given** a human pushed a new commit directly to Git `HEAD` after `svcs init`
  - **When** `svcs sync` runs
  - **Then** the `Git Compatibility Bridge` detects the new Git `HEAD`, incrementally re-indexes changed files into the `AST Graph`, and checks for `Contract Conflict`s before projecting SVCS `ChangeSet`s.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `repo_state` | `["clean git repo", "repo with external HEAD advance"]` | `["non-git dir", "dirty uncommitted git worktree"]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Unit & E2E Tests | `go test -race ./internal/bridge/... ./tests/integration/...` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
