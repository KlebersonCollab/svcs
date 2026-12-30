# ADR 0003: Ephemeral Materialized Workspace for Verification Proofs

## Status
Accepted

## Context
Every SVCS `ChangeSet` requires a `Verification Proof` confirming that affected tests (reachable via `verifies` edges in the `AST Graph`) pass in isolation before merging into the main graph. Existing compilers and test runners (`go test`, `pytest`) expect real files on disk.

## Decision
Implement an **Ephemeral Workspace** materializer (`internal/sandbox`) for MVP:
1. Materialize a temporary directory from the target `Intent Namespace`.
2. Hardlink (or fast-copy fallback on cross-volume Windows/Linux) unchanged files, and render only modified `Symbol`s back into their target source files.
3. Execute only the scoped test commands matching affected `verifies` nodes as an OS subprocess with timeout and environment sanitization, hashing exit code + stdout/stderr digest into the `Verification Proof`.

## Consequences
- **Positive**: Works out of the box on Windows/Linux/macOS without requiring Docker or root privileges; sub-second workspace materialization.
- **Negative / Trade-offs**: OS process isolation is weaker than full containerization (untrusted arbitrary code execution still needs Docker/Podman in v0.2).
