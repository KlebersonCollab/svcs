# Implementation Plan: Prune Stale Files on `svcs init` Re-run (`feat-16-init-prune-stale-files`)

## 1. Problem Statement & Motivation
Re-running `svcs init` on a repository that already has `.svcs/svcs.db` performs an upsert on currently tracked files, leaving symbols and edges from previously deleted files orphaned in the database.

## 2. Proposed Solution
1. In `internal/bridge/init.go`, after indexing the current `files` set, query distinct `file_path` values in `.svcs/svcs.db` and call `pruneDeletedFile(ctx, st, filePath)` for any `file_path` not present in the current `files` set.
2. Add `TestInitPrunesStaleFilesFromExistingDB` in `internal/bridge/init_test.go`.

## 3. Scope & File Boundaries
- `internal/bridge/init.go`
- `internal/bridge/init_test.go`
- `.specs/project/STATE.md`
