# Specification: Remove Deleted Files From AST Graph on `svcs sync` (`feat-15-sync-delete-cleanup`)

## Acceptance Criteria (BDD)

### AC-1: `svcs sync` Prunes Deleted Files From AST Graph
- **Given** a Git repository initialized with `svcs init` where `helper.go` (containing `HelperFn`) is indexed in `svcs.db`
- **When** `helper.go` is deleted (`git rm` / `os.Remove` + `git commit`) and `bridge.Sync` runs
- **Then** `HelperFn` and its edges are removed from `svcs.db` (`st.FindSymbolsByName(ctx, "HelperFn")` returns 0 symbols)
- **And** `SyncResult.ReindexedFiles` reflects the cleanup.
- **Sensor**: `go test -v ./internal/bridge/...`
