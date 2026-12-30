# Plan: GitHub Actions CI Workflow and Dogfooding

## 1. Problem Statement & Motivation
Currently, `.github/workflows/` only contains `codespell.yml`. There is no automated CI pipeline verifying Go CGO builds and tests across Linux and Windows, Node.js governance/hook unit tests, Python SDK tests, or SDD integrity checks on push and pull requests.

## 2. Scope & Boundaries
- **In Scope**:
  - Add `.github/workflows/ci.yml` running:
    - Go CGO (`CGO_ENABLED=1`) `go test -count=1 ./...` and `go build ./cmd/svcs` on `ubuntu-latest` and `windows-latest`.
    - Node.js unit tests (`.agents/scripts/svcs-hook.test.js`, `.agents/scripts/run-sdd-review.test.js`, `.agents/scripts/ci-workflow.test.js`).
    - Python SDK unit tests (`plugins/python-sdk/test_sdk.py`).
    - SDD integrity sensor (`node .agents/scripts/verify-sdd-integrity.js`).
  - Add `.agents/scripts/ci-workflow.test.js` to validate the CI workflow file structure, triggers, and required jobs.
  - Dogfood SVCS (`svcs sync`) after committing so the AST Graph and Cockpit stay aligned with `HEAD`.
- **Out of Scope**:
  - Publishing GitHub Releases or signing binaries.
  - Containerized Docker/Podman verification sandboxes (v0.2+).

## 3. High-Level Approach
1. Author a Node.js test (`.agents/scripts/ci-workflow.test.js`) asserting the presence of `.github/workflows/ci.yml`, `push`/`pull_request` triggers, CGO-enabled Go matrix (`ubuntu-latest`, `windows-latest`), Node/Python test steps, and SDD integrity check.
2. Create `.github/workflows/ci.yml` with minimal permissions (`contents: read`) and parallel jobs (`go-test`, `scripts-and-sdk`).
3. Run all local test suites and `run-sdd-review.js`, update `STATE.md`, commit, and run `.\.svcs\bin\svcs.exe sync`.

## 4. Dependencies & Prerequisites
- `go.mod` (`go 1.26.0`) and `scripts/svcs-dev.ps1` CGO conventions.
- Existing test suites in `.agents/scripts/*.test.js` and `plugins/python-sdk/test_sdk.py`.

## 5. Architectural Decision Records (ADRs)
- Follows `ADR-0001` (Go + `go-tree-sitter` requiring `CGO_ENABLED=1`) and `ADR-0002` (Python SDK plugin protocol). No new ADR required.
