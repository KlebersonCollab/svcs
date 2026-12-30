# Specification: SDD Tooling & NextEditor Board Plugin (`feat-00-sdd-tooling-and-board`)

## 1. User Stories
- **US-1**: As a developer using NextEditor, I want the `ai-sdd-board` plugin and SDD governance scripts tracked cleanly, so that pre-commit sensors pass and the SDD Cockpit auto-starts.

## 2. Business Rules & Invariants
- **BR-1**: `verify-sdd-integrity.js` and `check-spec-drift.js` MUST pass with exit code 0 on commit.

## 3. Acceptance Criteria (BDD)

### Happy Path (Success Scenarios)
- **AC-1: SDD Integrity & Spec Drift Pass**
  - **Given** all `.agents/scripts/*.js`, `.claude/hooks/protect-task-scaffolding.sh`, and `.nexteditor/plugins/ai-sdd-board/main.py` are declared in `tasks.md`
  - **When** `node .agents/scripts/verify-sdd-integrity.js` and `node .agents/scripts/check-spec-drift.js` run
  - **Then** both exit with code 0.

### Input & Validation Scenarios
- **AC-2: Invalid Feature ID Rejected**
  - **Given** an invalid or missing feature directory
  - **When** `run-spec-review.js` is invoked
  - **Then** the script exits non-zero with a clear diagnostic.

### Edge Cases & Exceptions (Resilience)
- **AC-3: Plugin Unload Stops Dashboard Server**
  - **Given** `ai-sdd-board` started `serve-dashboard.js`
  - **When** NextEditor unloads the plugin
  - **Then** `stop_dashboard()` terminates the child Node process without leaving orphans.

## 4. Test Data & Boundary Matrix
| Parameter / Field | Valid Inputs (Happy) | Invalid / Boundary Inputs (Edge) |
| :--- | :--- | :--- |
| `port` | `[3000]` | `[0, -1]` |

## 5. Verification Sensors
| Sensor | Command / Target | Success Threshold |
| :--- | :--- | :--- |
| SDD Integrity | `node .agents/scripts/verify-sdd-integrity.js` | Exit code 0 |
| Spec Drift | `node .agents/scripts/check-spec-drift.js` | Exit code 0 |
