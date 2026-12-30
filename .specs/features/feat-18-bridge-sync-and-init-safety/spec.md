# Specification: Bridge Sync Surgical Render and Init Safety

## 1. User Stories
- **US-1**: As a developer re-running `svcs init`, I want `bridge_state.json` to preserve `LastChangeSetID` and respect `.svcsignore` and exact `.git/info/exclude` lines, so that my sync cursor and ignore rules are never lost.
- **US-2**: As a developer running `svcs sync`, I want `renderStoreFilesToDisk` to splice only modified symbols into existing files, respect `.svcsignore` on `git diff`, and strictly validate verification proofs, so that non-symbol code/comments are preserved and unverified proofs are rejected.

## 2. Business Rules & Invariants
- **BR-1**: `bridge.Init` MUST preserve `LastChangeSetID` from `.svcs/bridge_state.json` if it already exists, updating only `LastSyncedSHA`.
- **BR-2**: `gitTrackedFiles` and `gitDiffFiles` MUST apply `ignore.LoadFromDir(repoDir)` so `.svcsignore` is honored in Git repositories.
- **BR-3**: `ensureGitExclude` MUST check exact trimmed lines rather than substring matching.
- **BR-4**: `renderStoreFilesToDisk` MUST perform surgical line-range splicing on existing files, preserving inter-symbol comments, mid-file `var`/`const` blocks, and trailing code after the last symbol.
- **BR-5**: `isProofVerified` MUST accept only JSON with `exit_code == 0` or an exact `"exit_code=0"` token.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Preserve `LastChangeSetID` on Re-Init**
  - **Given** `.svcs/bridge_state.json` has `last_changeset_id: "cs_1"`
  - **When** `bridge.Init` is re-run
  - **Then** `last_changeset_id` remains `"cs_1"` while `last_synced_sha` is updated to current `HEAD`

- **AC-2: Respect `.svcsignore` in Git Mode**
  - **Given** a Git repository with `.svcsignore` excluding a tracked file
  - **When** `bridge.Init` or `bridge.Sync` runs
  - **Then** the ignored file is excluded from indexing and reindexing

- **AC-3: Exact-Line `ensureGitExclude`**
  - **Given** `.git/info/exclude` contains `# .svcs/` as a comment
  - **When** `bridge.Init` runs
  - **Then** `.svcs/` is appended as its own exact line

- **AC-4: Surgical Line-Range Splicing in `renderStoreFilesToDisk`**
  - **Given** a Go file with inter-symbol comments, a mid-file `const`/`var` block, and trailing code after the last symbol
  - **When** `bridge.Sync` renders an updated symbol body to disk
  - **Then** the updated symbol is spliced at its line range and all inter-symbol comments, `const`/`var` blocks, and trailing code are preserved verbatim

### Input & Validation Scenarios
- **AC-5: Strict `isProofVerified` Validation**
  - **Given** a ChangeSet with `VerificationProof` set to `"exit_code=01"`, `"not_exit_code=0"`, or `{"status":"ok"}`
  - **When** `bridge.Sync` validates the proof without `AllowUnverified`
  - **Then** `bridge.Sync` rejects it with `ErrUnverifiedSync`, while accepting `{"exit_code":0}` and `"exit_code=0;tests=1"`

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
|---|---|---|
| `VerificationProof` | `{"exit_code":0}`, `"exit_code=0;tests=1"` | `""`, `"exit_code=01"`, `"exit=0"`, `{"ok":true}` |
| `.git/info/exclude` | `".svcs/\n"` | `"# .svcs/\n"` (comment only) |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
|---|---|---|
| Bridge Tests | `$env:CGO_ENABLED="1"; $env:CC="zig cc"; go test -v -count=1 ./internal/bridge/...` | 100% pass |
| Spec Drift | `node .agents/scripts/check-spec-drift.js --working-tree` | 0 drifting files |
