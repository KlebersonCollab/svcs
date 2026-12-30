# Specification: Prune Stale Files on `svcs init` Re-run (`feat-16-init-prune-stale-files`)

## Acceptance Criteria (BDD)

### AC-1: `svcs init` Removes Symbols From Deleted Files on Re-run
- **Given** a repository previously initialized with `svcs init` where `old.go` (`OldFn`) was indexed in `.svcs/svcs.db`
- **When** `old.go` is deleted from the repository and `svcs init` is run again
- **Then** `OldFn` and its edges are pruned from `.svcs/svcs.db` (`st.FindSymbolsByName(ctx, "OldFn")` returns 0 results).
- **Sensor**: `go test -v ./internal/bridge/...`
