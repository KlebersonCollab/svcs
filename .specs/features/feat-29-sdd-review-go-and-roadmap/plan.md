# Plan: Support Go Test Runner in run-sdd-review.js and Sync ROADMAP.md

## 1. Problem Statement & Motivation
`run-sdd-review.js` unconditionally invokes `npm test`, which fails on Go repositories without `package.json` (producing a false-negative `REQUESTS CHANGES` verdict). Additionally, `.specs/project/ROADMAP.md` still shows milestones `M1`–`M5` as unchecked despite `feat-01`–`feat-28` being completed.

## 2. Scope & Boundaries
- **In Scope**:
  - Update `.agents/scripts/run-sdd-review.js` to detect `package.json` (`scripts.test`), Windows `scripts/svcs-dev.ps1` + `go.mod`, or `go.mod` (`go test -count=1 ./...`).
  - Update `.specs/project/ROADMAP.md` to mark completed milestones `M1`–`M5` as `[x]`.
  - Update `.specs/project/STATE.md` to reflect `feat-29`.
- **Out of Scope**:
  - Modifying Go core packages or unrelated SDD scripts.

## 3. High-Level Approach
Add `detectTestCommand()` in `.agents/scripts/run-sdd-review.js` and update `.specs/project/ROADMAP.md` milestones.

## 4. Dependencies & Prerequisites
- `feat-26-windows-cgo-script` (`scripts/svcs-dev.ps1`)
- `feat-28-fix-go-type-sync`

## 5. Architectural Decision Records (ADRs)
- No new ADR required.
