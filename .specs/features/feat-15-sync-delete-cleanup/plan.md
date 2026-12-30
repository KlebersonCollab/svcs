# Implementation Plan: Remove Deleted Files From AST Graph on `svcs sync` (`feat-15-sync-delete-cleanup`)

## 1. Problem Statement & Motivation
When a tracked file is deleted in Git, `bridge.Sync` in `internal/bridge/sync.go` currently skips `os.ReadFile` errors (`continue`), leaving stale symbols and edges in `.svcs/svcs.db`. Because SVCS serves as a live semantic query of the repository, deleted files must be pruned from the AST Graph during `svcs sync`.

## 2. Proposed Solution
1. In `internal/bridge/sync.go`:
   - When `os.ReadFile` returns `os.ErrNotExist` for a file in `git diff --name-only`:
     - Call `pruneFileFromGraph(ctx, st, rel)` which lists all symbols for `rel` via `st.ListSymbolsByFile(ctx, rel)`, deletes their outgoing edges (`st.DeleteEdgesFrom`) and the symbols (`st.DeleteSymbol`), and increments `res.ReindexedFiles` when at least one symbol was removed.
   - Also prune any orphaned symbols in `svcs.db` whose `file_path` no longer exists on disk during `Sync` (so previously deleted files like `.nexteditor/plugins/ai-sdd-board/main.py` are cleaned up too).
2. Add unit test `TestSyncRemovesDeletedFilesFromGraph` in `internal/bridge/sync_test.go`.

## 3. Scope & File Boundaries
- `internal/bridge/sync.go`
- `internal/bridge/sync_test.go`
- `.specs/project/STATE.md`
