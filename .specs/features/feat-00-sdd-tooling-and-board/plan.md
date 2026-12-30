# Plan: SDD Tooling & NextEditor Board Plugin (`feat-00-sdd-tooling-and-board`)

## 1. Problem Statement & Motivation
The repository includes SDD governance scripts (`.agents/scripts/*.js`), Claude lifecycle hook protection (`.claude/hooks/protect-task-scaffolding.sh`), and the NextEditor `ai-sdd-board` plugin (`.nexteditor/plugins/ai-sdd-board/main.py`). All executable scripts must be declared in an active feature `tasks.md` to satisfy `check-spec-drift.js`.

## 2. Scope & Boundaries
- **In Scope**:
  - Governance & sensor scripts under `.agents/scripts/`.
  - Hook guard `.claude/hooks/protect-task-scaffolding.sh`.
  - NextEditor plugin `.nexteditor/plugins/ai-sdd-board/main.py` and `.agents/dashboard/dist/index.html`.
- **Out of Scope**:
  - SVCS Go/Python application code (`feat-01` through `feat-07`).

## 3. High-Level Approach
Track all SDD bootstrap scripts and editor board integration under `feat-00-sdd-tooling-and-board` so pre-commit `check-spec-drift.js` passes with zero orphaned files.

## 4. Dependencies & Prerequisites
- Node.js 18+ and NextEditor Python plugin runtime.

## 5. Architectural Decision Records (ADRs)
- Governed by `AGENTS.md` SDD Integrity & Spec Drift rules.
