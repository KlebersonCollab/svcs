# Domain Glossary (CONTEXT.md)

Canonical definitions for all SVCS domain concepts. All feature specifications, ADRs, and code modules MUST use these exact terms.

| Term | Canonical Definition |
| :--- | :--- |
| **AST Graph** | The repository's primary versioned, content-addressed directed graph where nodes are logical `Symbol`s (plus file/module containers) and edges represent semantic relationships (`calls`, `implements`, `verifies`, `imports`). |
| **Symbol** | The atomic unit of versioning in SVCS: a discrete logical declaration parsed from AST (e.g., function, method, struct, class, interface, HTTP/RPC endpoint, unit test). |
| **Symbol ID** | A stable, deterministic identifier assigned to a `Symbol` that persists across formatting changes, line-number shifts, and file/directory moves. |
| **Content Hash** | A cryptographic hash (SHA-256) of a `Symbol`'s normalized AST subtree (excluding whitespace/comments unless semantically significant), used for deduplication and content-addressed storage. |
| **Signature / Contract** | The public interface of a `Symbol` (name, parameter types/arity, return types, exported visibility). Changes to a `Signature` trigger contract-compatibility checks across incoming `calls` and `implements` edges. |
| **Dependency Edge** | A typed directed edge in the `AST Graph`: `calls` (caller -> callee), `implements` (concrete type -> interface/protocol), `verifies` (test symbol -> target symbol), `contains` (module/file -> symbol). |
| **Intent Namespace** | An ephemeral, Copy-on-Write (CoW) workspace pointer layered over a base `ChangeSet` in the `AST Graph`. Enables isolated parallel agent edits at near-zero disk/I/O cost. |
| **Optimistic Contract Lock** | Concurrency control that permits multiple `Intent Namespace`s to modify different `Symbol`s within the same source file simultaneously without conflict, as long as their `Contract`s and symbol bodies do not collide. |
| **Contract Conflict** | A semantic merge failure detected by `merge.simulate` when Namespace A modifies a `Symbol`'s `Signature` while Namespace B adds or retains a `calls`/`implements` edge referencing the prior `Signature`. |
| **ChangeSet** | The atomic commit unit in SVCS, composed of 3 mandatory structured blocks: `Intent / Constraint`, `Semantic Diff`, and `Verification Proof`. |
| **Intent / Constraint** | Structured metadata linking a `ChangeSet` to its originating requirement (e.g., PRD/Spec ID, Gherkin AC, or prompt) and invariants that must hold. |
| **Semantic Diff** | Machine- and human-readable summary of symbol-level changes (e.g., signature modified, error branch added, contract preserved) rather than raw line insertions/deletions. |
| **Verification Proof** | A signed/hashed attestation recording the exact test subset executed (derived from `verifies` edges in the affected subgraph), execution exit code, duration, and compact stdout/stderr digest inside an isolated `Ephemeral Workspace`. |
| **Ephemeral Workspace** | A temporary materialized directory on disk (using hardlinks/CoW for unchanged files) projected from an `Intent Namespace` to run native compilers, linters, and test suites for `Verification Proof` generation. |
| **MCP Daemon** | The native Model Context Protocol server embedded in SVCS, supporting `stdio` and `Streamable HTTP` transports, exposing `graph.query`, `namespace.fork`, `symbol.patch`, `merge.simulate`, and `history.why`. |
| **Plugin** | An external extension process (e.g., written in Python) communicating with the Go SVCS core over JSON-RPC stdio to provide custom language analyzers, semantic linters, or verification hooks. |
| **Git Compatibility Bridge** | The interoperability layer (`svcs init` and `svcs sync`) that ingests standard Git repositories into the `AST Graph` and projects verified `ChangeSet`s back to clean Git commits/PR descriptions. |
