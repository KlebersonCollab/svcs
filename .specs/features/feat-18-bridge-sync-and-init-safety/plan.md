# Plan: Bridge Sync Surgical Render and Init Safety

## 1. Problem Statement & Motivation
Two safety gaps exist in `internal/bridge`:
1. `bridge.Init` overwrites `.svcs/bridge_state.json` with an empty `LastChangeSetID`, causing `svcs sync` to replay already-synced ChangeSets after a re-init. Additionally, `gitTrackedFiles` ignores `.svcsignore`, and `ensureGitExclude` uses substring matching (`strings.Contains`) which can be fooled by commented lines like `# .svcs/`.
2. `bridge.Sync`'s `renderStoreFilesToDisk` reconstructs entire files from symbol bodies, destroying inter-symbol comments, mid-file `var`/`const` blocks, and trailing code. Furthermore, `gitDiffFiles` does not apply `.svcsignore`, and `isProofVerified` uses loose substring matching (`exit_code=0` or `exit=0`).

## 2. Scope & Boundaries
- **In Scope**:
  - `internal/bridge/init.go`: preserve `LastChangeSetID` on re-init, apply `ignore.LoadFromDir` in `gitTrackedFiles`, and use exact trimmed-line matching in `ensureGitExclude`.
  - `internal/bridge/sync.go`: surgical line-range splicing in `renderStoreFilesToDisk`, `.svcsignore` filtering in `gitDiffFiles`, and strict JSON / exact token verification in `isProofVerified`.
  - `internal/bridge/init_test.go` and `internal/bridge/sync_test.go`: unit tests covering all new behaviors.
- **Out of Scope**:
  - `cmd/svcs/main.go`, `internal/mcp/`, `internal/namespace/`, `internal/merge/`, `internal/sandbox/`, `internal/ui/`.

## 3. High-Level Approach
- Load existing `.svcs/bridge_state.json` during `bridge.Init` (if present) and update only `LastSyncedSHA` while preserving `LastChangeSetID`.
- Reuse `internal/ignore.LoadFromDir` in `gitTrackedFiles` and `gitDiffFiles` so `.svcsignore` is honored consistently in Git mode.
- Split `.git/info/exclude` into trimmed lines when checking for existing patterns.
- In `renderStoreFilesToDisk`, when the target file exists on disk, splice each in-range symbol's `Body` at `[StartLine, EndLine]` while preserving all surrounding lines (inter-symbol comments, `var`/`const` blocks, trailing code), and append any new symbols not yet in the file.
- In `isProofVerified`, parse JSON `{"exit_code": 0}` when the proof is a JSON object, or match the exact `"exit_code=0"` token when delimited.

## 4. Dependencies & Prerequisites
- `internal/ignore` (`LoadFromDir`, `Matcher.Match`)
- `internal/store` (`Symbol`, `ChangeSet`)

## 5. Architectural Decision Records (ADRs)
- None required; adheres to existing bridge and ignore package boundaries.
