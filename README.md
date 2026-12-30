# SVCS — Semantic Version Control System

**Git tracks lines of text. SVCS tracks code symbols, contracts, and verification proofs.**

SVCS is an AI-native **Semantic Version Control System** built in Go with Tree-sitter and SQLite (WAL). It sits seamlessly alongside Git: you install it once, run `svcs init` in any repository, and get symbol-level indexing, isolated Copy-on-Write (CoW) workspaces for parallel AI agents, contract conflict detection, a local Cockpit UI, and a native **MCP (Model Context Protocol)** server.

---

## Why SVCS?

When multiple AI coding agents (or developers) work on the same repository concurrently using plain Git:
- **False merge conflicts** happen when two agents edit different functions in the same file.
- **Silent contract breaks** happen when Agent A changes a function signature while Agent B still calls the old one—even if Git merges the text cleanly.
- **Wasted context** happens when agents read entire files instead of just the symbol and its callers/callees.

SVCS solves this without replacing GitHub/GitLab:
1. **AST Graph**: Parses source files into logical **Symbols** (`function`, `method`, `struct`, `class`, `interface`, `enum`, `table`, `test`) and **Dependency Edges** (`calls`, `verifies`), stored in SQLite (WAL) with formatting-invariant SHA-256 content hashes.
2. **CoW Intent Namespaces**: Agents fork lightweight namespaces (`namespace_fork`) to edit symbols in parallel—even inside the same file—with zero worktree thrashing.
3. **Contract Conflict Detection**: `merge_simulate` checks signature compatibility and body collisions before anything lands.
4. **Verification Proofs**: `namespace_verify` materializes an ephemeral workspace, runs affected tests, and attaches a proof to the `ChangeSet` (`namespace_commit`).
5. **Git Compatibility Bridge**: `svcs init` and `svcs sync` keep your Git repository and SVCS AST Graph in sync.

---

## Quick Start (Like Git, in 3 Steps)

### 1. Install / Build Once

Requirements:
- **Go 1.26+**
- A **C compiler** (`gcc` or `zig cc`) with `CGO_ENABLED=1` (required by `go-tree-sitter`)

```powershell
# Windows (PowerShell with Zig CC)
$env:CGO_ENABLED = "1"
$env:CC = "zig cc"
go build -o svcs.exe ./cmd/svcs
```

```bash
# Linux / macOS
CGO_ENABLED=1 go build -o svcs ./cmd/svcs
```

Move `svcs` / `svcs.exe` to a folder on your `PATH` (or keep it in `.svcs/bin/svcs.exe`).

### 2. Initialize Any Project (`svcs init`)

Just like `git init`, run `svcs init` inside any project folder:

```bash
cd my-project
svcs init
```

What `svcs init` does automatically:
- Creates `.svcs/svcs.db` and indexes all supported source files (respecting `.gitignore` and `.svcsignore`).
- Adds `.svcs/` and default hook files to `.git/info/exclude` so your `git status` stays clean.
- Installs default Antigravity lifecycle hooks in `.agents/hooks.json` and `.agents/scripts/svcs-hook.js` (use `--no-hooks` to skip).

### 3. Open the Cockpit UI or Connect Your AI IDE

**Visual Dashboard (Cockpit UI):**
```bash
svcs ui
```
Opens `http://127.0.0.1:7432/` showing indexed symbols, edges, active namespaces, ChangeSets, and configuration.

**Connect to an AI IDE / Agent via MCP:**
Point your MCP client (Antigravity, NextEditor, Claude Code, Cursor, etc.) to:
```json
{
  "mcpServers": {
    "svcs": {
      "command": "svcs",
      "args": ["serve", "--data-dir", ".svcs", "--repo-dir", "."]
    }
  }
}
```
Or run over **Streamable HTTP** (`2025-03-26` MCP spec):
```bash
svcs serve --http 127.0.0.1:8080 --data-dir .svcs --repo-dir .
```

---

## CLI Commands Reference

| Command | Description | Key Flags |
|---|---|---|
| `svcs init [dir]` | Initialize `.svcs/` and index repository | `--require-git` (fail if not a Git repo), `--no-hooks` (skip `.agents/` hooks) |
| `svcs sync [dir]` | Reindex clean Git commits and project verified ChangeSets | `--allow-unverified` (allow syncing unverified ChangeSets) |
| `svcs serve` | Start the MCP server (`stdio` by default) | `--http <addr>`, `--data-dir <dir>`, `--repo-dir <dir>` |
| `svcs ui` | Launch the local Cockpit web UI | `--addr <host:port>` (default `127.0.0.1:7432`), `--data-dir <dir>`, `--no-open` |
| `svcs version` | Print the SVCS version | — |
| `svcs help` | Show CLI usage | — |

---

## MCP Tools Reference

Once connected, AI agents have access to 7 semantic tools:

| Tool | Purpose | Required Arguments |
|---|---|---|
| `graph_query` | Query a symbol and its dependency subgraph (`calls`, `verifies`) | `symbol` (`depth` optional, 0–10) |
| `history_why` | Retrieve `ChangeSet` intent and verification proofs for a symbol or ID | `target` |
| `namespace_fork` | Create an isolated Copy-on-Write `Intent Namespace` | `intent_id` (`base_changeset_id` optional) |
| `symbol_patch` | Validate syntax and patch a symbol inside a namespace | `intent_id`, `symbol_id`, `new_code` |
| `merge_simulate` | Dry-run semantic merge between two namespaces | `ns_a`, `ns_b` |
| `namespace_verify` | Materialize an ephemeral workspace and run affected tests | `intent_id` (`source_dir`, `timeout_seconds` optional) |
| `namespace_commit` | Commit a 3-block `ChangeSet` into the main AST Graph | `intent_id`, `intent` (`verification_proof`, `parent_id`, `allow_unverified` optional) |

*(Legacy dot-separated aliases like `graph.query` are also accepted by the server for backward compatibility.)*

---

## Supported Languages (14 Native Tree-sitter Adapters)

SVCS extracts symbols, normalized AST hashes, and dependency edges natively for:

- **Systems & Backend**: Go (`.go`), Rust (`.rs`), C (`.c`, `.h`), C++ (`.cpp`, `.cc`, `.cxx`, `.hpp`, `.hh`, `.hxx`), Java (`.java`), C# (`.cs`)
- **Web & Scripting**: TypeScript / TSX (`.ts`, `.mts`, `.cts`, `.tsx`), JavaScript (`.js`, `.mjs`, `.cjs`, `.jsx`), Python (`.py`), PHP (`.php`), Ruby (`.rb`), Lua (`.lua`)
- **Data & Shell**: SQL (`.sql`), Bash (`.sh`, `.bash`)

---

## Typical Multi-Agent Workflow

1. **Explore**: Agent calls `graph_query("CalculateTax", depth=2)` instead of reading entire files.
2. **Isolate**: Agent A forks `ns-tax` and Agent B forks `ns-discount` via `namespace_fork`.
3. **Patch**: Both agents edit their symbols via `symbol_patch` (even in the same file).
4. **Simulate**: `merge_simulate("ns-tax", "ns-discount")` verifies there are no contract or body collisions.
5. **Verify & Commit**: `namespace_verify` runs affected tests in an ephemeral workspace; `namespace_commit` records the `ChangeSet` with its `VerificationProof`.
6. **Sync to Git**: Run `git commit` and `svcs sync` to keep Git and SVCS aligned.

---

## Python Plugin SDK

External language analyzers or custom verification hooks can be written in Python using the JSON-RPC stdio SDK in [`plugins/python-sdk/svcs_plugin.py`](plugins/python-sdk/svcs_plugin.py).

```bash
python -m unittest discover -s plugins/python-sdk -p "test_*.py"
```

---

## Running Tests

```powershell
# Go test suite (13 packages)
$env:CGO_ENABLED = "1"
$env:CC = "zig cc"
go vet ./...
go test -count=1 ./...

# Lifecycle hooks tests
node --test .agents/scripts/svcs-hook.test.js

# Python Plugin SDK tests
python -m unittest discover -s plugins/python-sdk -p "test_*.py"
```
