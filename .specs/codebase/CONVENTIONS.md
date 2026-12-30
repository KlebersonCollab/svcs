# Coding Conventions

- **Go Style**: Standard `gofmt`, explicit error wrapping (`fmt.Errorf("context: %w", err)`), context propagation (`ctx context.Context`) on all store/IPC/sandbox calls.
- **Package Boundaries**: No circular imports; `internal/store` defines interfaces implemented by SQLite backend.
- **Testing**: Table-driven unit tests (`*_test.go`) alongside integration tests using real temporary Git/SVCS repositories (`t.TempDir()`).
- **Zero-Host Pollution**: All SVCS runtime data lives inside `.svcs/` (gitignored by default except optional config); ephemeral verification workspaces live in OS temp dir and are cleaned up via `defer`.
- **Docs**: All documentation in English; root directory stays clean per `AGENTS.override.md`.
