# Technical Map (Target Module Layout)

```text
svcs/
├── cmd/
│   └── svcs/
│       └── main.go              # CLI entrypoint (init, sync, serve, status)
├── internal/
│   ├── store/                   # SQLite WAL content-addressed store
│   ├── parser/                  # go-tree-sitter Go & Python adapters + Symbol ID
│   ├── graph/                   # AST Graph queries (depth traversal, history.why)
│   ├── namespace/               # CoW Intent Namespace fork/patch/discard
│   ├── merge/                   # Optimistic contract lock & merge.simulate
│   ├── sandbox/                 # Ephemeral Workspace materializer & Verification Proof
│   ├── mcp/                     # MCP Daemon (stdio + Streamable HTTP)
│   ├── plugin/                  # JSON-RPC stdio host for Python plugins
│   └── bridge/                  # Git Compatibility Bridge (init / sync)
├── plugins/
│   └── python-sdk/              # Reference Python plugin SDK & example analyzer
├── tests/
│   └── integration/             # End-to-end multi-agent & Git bridge tests
└── go.mod
```
