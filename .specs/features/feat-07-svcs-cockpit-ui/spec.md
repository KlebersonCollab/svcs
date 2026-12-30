# Specification: SVCS Cockpit Web UI & Config (`feat-07-svcs-cockpit-ui`)

## 1. User Stories
- **US-1**: As a developer, I want to run `svcs ui` to open a local visual dashboard, so that I can inspect AST symbols, active `Intent Namespace`s, `ChangeSet` traceability, MCP status, and `.svcs/config.json` in one place.

## 2. Business Rules & Invariants
- **BR-1**: The UI MUST be embedded inside the `svcs` Go binary (`//go:embed`) with zero external runtime asset dependencies.
- **BR-2**: `POST /api/config` MUST validate `verification_timeout_seconds > 0` before persisting `.svcs/config.json`.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: Cockpit Serves UI and Live Traceability Endpoints**
  - **Given** an initialized `.svcs` directory with indexed `Symbol`s, an active `Intent Namespace`, and a `ChangeSet`
  - **When** `GET /`, `GET /api/status`, `GET /api/graph`, `GET /api/namespaces`, and `GET /api/changesets` are requested
  - **Then** `/` returns HTTP 200 HTML and all JSON endpoints return HTTP 200 with accurate symbol, namespace, MCP tool, and ChangeSet data.

### Input & Validation Scenarios
- **AC-2: Invalid Config Rejected on `POST /api/config`**
  - **Given** a running Cockpit handler
  - **When** `POST /api/config` is sent with `verification_timeout_seconds <= 0` or malformed JSON
  - **Then** the server returns HTTP 400 and leaves `.svcs/config.json` unchanged.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Missing `.svcs` State Handled Gracefully**
  - **Given** an empty `.svcs` directory with no prior `ChangeSet`s or `config.json`
  - **When** `/api/status` and `GET /api/config` are requested
  - **Then** the server returns HTTP 200 with zeroed counts and default configuration values.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `verification_timeout_seconds` | `[10, 30, 120]` | `[0, -5]` |
| `addr` | `["127.0.0.1:7432", "127.0.0.1:0"]` | `["invalid:addr:99999"]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| Vet | `go vet ./...` | 0 errors |
| Tests | `go test -count=1 ./internal/ui/... ./cmd/svcs/...` | 100% pass |
| Build | `go build ./cmd/svcs` | Exit code 0 |
