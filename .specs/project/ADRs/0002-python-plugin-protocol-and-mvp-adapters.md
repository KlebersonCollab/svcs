# ADR 0002: Go + Python MVP Adapters and Python-Friendly Plugin Protocol

## Status
Accepted

## Context
The core engine is written in Go, while the ecosystem needs extensible language adapters and custom semantic analyzers (e.g., written in Python by users or AI teams) without recompiling the Go core binary.

## Decision
1. **MVP Built-in Adapters**: Ship native `go-tree-sitter` adapters for **Go** and **Python** in MVP.
2. **External Plugin Protocol**: Define a language-agnostic **JSON-RPC 2.0 over stdio** subprocess `Plugin` protocol (`internal/plugin`). Any executable (e.g., a Python script `svcs-plugin-xyz.py`) can register capabilities (`parse_symbols`, `extract_edges`, `semantic_lint`) and run out-of-process.

## Consequences
- **Positive**: Immediate dogfooding on Go + Python repositories; Python developers can write custom SVCS analyzers/plugins without touching Go or CGO.
- **Negative / Trade-offs**: Subprocess IPC adds minor serialization overhead per call (mitigated by batching symbol payloads and keeping long-lived plugin worker processes).
