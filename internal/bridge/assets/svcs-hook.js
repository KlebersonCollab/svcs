#!/usr/bin/env node
'use strict';

/**
 * Antigravity Native Lifecycle Hook Runner for SVCS Semantic VCS
 *
 * Executes SessionStart, PreToolUse, and Stop hooks for `.agents/hooks.json`.
 * Zero external npm dependencies; uses Node.js built-ins only.
 */

const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');

const REPO_ROOT = path.resolve(__dirname, '../..');

function resolveRootDir(payload, options = {}) {
  if (options.rootDir) return options.rootDir;
  if (payload && Array.isArray(payload.workspacePaths) && payload.workspacePaths[0]) {
    return payload.workspacePaths[0];
  }
  return REPO_ROOT;
}

function readBridgeState(rootDir) {
  const statePath = path.join(rootDir, '.svcs', 'bridge_state.json');
  if (!fs.existsSync(statePath)) return null;
  try {
    return JSON.parse(fs.readFileSync(statePath, 'utf8'));
  } catch {
    return null;
  }
}

function getGitHead(rootDir) {
  try {
    return execFileSync('git', ['rev-parse', 'HEAD'], {
      cwd: rootDir,
      encoding: 'utf8',
      timeout: 3000,
      stdio: ['ignore', 'pipe', 'ignore']
    }).trim();
  } catch {
    return '';
  }
}

function isWorkingTreeClean(rootDir) {
  try {
    const out = execFileSync('git', ['status', '--porcelain'], {
      cwd: rootDir,
      encoding: 'utf8',
      timeout: 3000,
      stdio: ['ignore', 'pipe', 'ignore']
    });
    return out.trim().length === 0;
  } catch {
    return false;
  }
}

function listOpenNamespaces(rootDir) {
  const nsDbPath = path.join(rootDir, '.svcs', 'namespaces.db');
  if (!fs.existsSync(nsDbPath)) return [];
  try {
    const { DatabaseSync } = require('node:sqlite');
    const db = new DatabaseSync(nsDbPath, { readOnly: true });
    try {
      const tableCheck = db
        .prepare("SELECT name FROM sqlite_master WHERE type='table' AND name='namespaces'")
        .get();
      if (!tableCheck) return [];
      const rows = db.prepare('SELECT intent_id FROM namespaces ORDER BY created_at ASC').all();
      return rows.map((r) => String(r.intent_id));
    } finally {
      db.close();
    }
  } catch {
    return [];
  }
}

function countOpenNamespaces(rootDir) {
  return listOpenNamespaces(rootDir).length;
}

function handleSessionStart(payload = {}, options = {}) {
  const rootDir = resolveRootDir(payload, options);
  const svcsDbPath = path.join(rootDir, '.svcs', 'svcs.db');
  if (!fs.existsSync(svcsDbPath)) {
    return {};
  }

  const bridge = readBridgeState(rootDir);
  const lastSynced = bridge && bridge.last_synced_sha ? String(bridge.last_synced_sha) : '';
  const headSHA = (options.getGitHead ? options.getGitHead(rootDir) : getGitHead(rootDir)) || '';
  const openNamespaces = listOpenNamespaces(rootDir);

  let syncLine = '- SVCS Bridge: initialized';
  if (lastSynced && headSHA) {
    syncLine =
      lastSynced === headSHA
        ? `- SVCS Bridge: in sync with HEAD (${headSHA.slice(0, 7)})`
        : `- SVCS Bridge: OUT OF SYNC (last_synced=${lastSynced.slice(0, 7)}, HEAD=${headSHA.slice(0, 7)}). Run .\\.svcs\\bin\\svcs.exe sync when working tree is clean.`;
  }

  const nsLine =
    openNamespaces.length > 0
      ? `- Open Intent Namespaces (${openNamespaces.length}): ${openNamespaces.join(', ')}`
      : '- Open Intent Namespaces: 0';

  const message = [
    '🧭 [SVCS SEMANTIC VCS GATE — MANDATORY WORKFLOW]:',
    'This repository runs SVCS with active MCP tools (`call_mcp_tool` with `ServerName: "svcs"`). Prioritize SVCS tools over raw `read_file` and `grep`:',
    '1. Search & Explore FIRST: Use `graph_search` (FTS5) instead of `grep`, and `graph_query(view="skeleton"|"hybrid", max_tokens=2000)` + `impact_analyze` + `history_why` BEFORE `read_file` on source code.',
    '2. Programmatic Tool Calling: For multi-step queries/edits, prefer `svcs_exec` to run `svcs.*` pipelines in one round-trip without context bloat.',
    '3. Isolate Edits: Fork via `namespace_fork`, edit via `symbol_add` / `symbol_patch` / `symbol_delete` / `symbol_revert`, merge via `merge_simulate` + `merge_apply`, and rebase via `namespace_rebase` if base drifted.',
    '4. Verify & Commit: Run `namespace_verify` (enforces tests, compile-first, and `.svcs/invariants.json`) -> `namespace_commit` (strict `overlay_hash` bound) before `git commit`, then `.\\.svcs\\bin\\svcs.exe sync`.',
    'MCP Tool Signatures (`ServerName: "svcs"`):',
    '- graph_search: { query: string, scope?: "all"|"symbols"|"changesets", limit?: int(20) }',
    '- graph_query: { symbol: string, depth?: int(1), view?: "full"|"skeleton"|"hybrid", direction?: "both"|"incoming"|"outgoing", edge_kinds?: string[], max_tokens?: int(0) }',
    '- impact_analyze: { symbol?: string, intent_id?: string, max_depth?: int(5) }',
    '- history_why: { target: string }',
    '- svcs_exec: { code: string, timeout_seconds?: int(10) }',
    '- namespace_fork: { intent_id: string, base_changeset_id?: string }',
    '- namespace_list: {}',
    '- namespace_discard: { intent_id: string }',
    '- namespace_rebase: { intent_id: string, base_changeset_id?: string }',
    '- symbol_add: { intent_id: string, file_path: string, code: string }',
    '- symbol_patch: { intent_id: string, symbol_id: string, new_code: string }',
    '- symbol_delete: { intent_id: string, symbol_id: string }',
    '- symbol_revert: { intent_id: string, symbol_id: string, changeset_id?: string }',
    '- merge_simulate: { ns_a: string, ns_b: string }',
    '- merge_apply: { ns_a: string, ns_b: string, target_ns?: string }',
    '- namespace_verify: { intent_id: string, source_dir?: string, timeout_seconds?: int(30) }',
    '- namespace_commit: { intent_id: string, intent: string, parent_id?: string, verification_proof?: string, allow_unverified?: bool(false) }',
    '- plugin_call: { plugin: string, method: string, params?: any, timeout_seconds?: int(10) }',
    syncLine,
    nsLine
  ].join('\n');

  return {
    injectSteps: [
      {
        systemMessage: {
          systemMessage: message
        }
      }
    ]
  };
}

const SUPPORTED_CODE_EXTS = new Set([
  '.go', '.py', '.c', '.h', '.cpp', '.cc', '.cxx', '.hpp', '.hh', '.hxx',
  '.rs', '.js', '.mjs', '.cjs', '.jsx', '.ts', '.mts', '.cts', '.tsx',
  '.lua', '.java', '.cs', '.php', '.rb', '.sql', '.sh', '.bash'
]);

function handlePreToolUse(payload = {}, options = {}) {
  const rootDir = resolveRootDir(payload, options);
  const toolCall = payload && payload.toolCall;
  if (!toolCall || typeof toolCall !== 'object') {
    return { decision: 'allow' };
  }

  const toolName = String(toolCall.name || '').toLowerCase();
  const args = toolCall.args || {};

  if (toolName === 'edit_file' || toolName === 'write_file') {
    const svcsDbPath = path.join(rootDir, '.svcs', 'svcs.db');
    if (!fs.existsSync(svcsDbPath)) {
      return { decision: 'allow' };
    }
    const targetPath = String(args.Path || args.path || '');
    const normalized = targetPath.replace(/\\/g, '/');
    if (!targetPath || normalized.includes('/.agents/') || normalized.startsWith('.agents/')) {
      return { decision: 'allow' };
    }
    const ext = path.extname(targetPath).toLowerCase();
    if (!SUPPORTED_CODE_EXTS.has(ext)) {
      return { decision: 'allow' };
    }
    const openNamespaces = listOpenNamespaces(rootDir);
    if (openNamespaces.length === 0) {
      return {
        decision: 'deny',
        reason: `🧭 [SVCS EDIT GATE] Before editing "${path.basename(targetPath)}" (${ext}), inspect dependencies with graph_query and open an isolated workspace with namespace_fork (or patch via symbol_patch -> namespace_verify -> namespace_commit).`
      };
    }
    return { decision: 'allow' };
  }

  if (toolName !== 'run_command') {
    return { decision: 'allow' };
  }

  const cmdLine = String(args.CommandLine || args.command || '');
  if (!/\bgit\s+commit\b/i.test(cmdLine)) {
    return { decision: 'allow' };
  }

  const openNamespaces = listOpenNamespaces(rootDir);
  if (openNamespaces.length > 0) {
    return {
      decision: 'deny',
      reason: `🚫 [SVCS NAMESPACE GATE] Cannot run "git commit" while ${openNamespaces.length} open Intent Namespace(s) exist (${openNamespaces.join(', ')}). Run namespace_verify + namespace_commit (or discard the namespace) first.`
    };
  }

  return { decision: 'allow' };
}

function handleStop(payload = {}, options = {}) {
  const terminationReason = String(payload.terminationReason || 'NO_TOOL_CALL');
  const executionNum = typeof payload.executionNum === 'number' ? payload.executionNum : 1;

  if (terminationReason !== 'NO_TOOL_CALL' || executionNum > 1 || executionNum <= 0) {
    return { decision: 'allow' };
  }

  const rootDir = resolveRootDir(payload, options);
  const bridge = readBridgeState(rootDir);
  if (!bridge || !bridge.last_synced_sha) {
    return { decision: 'allow' };
  }

  const headSHA = options.getGitHead ? options.getGitHead(rootDir) : getGitHead(rootDir);
  if (!headSHA || headSHA === bridge.last_synced_sha) {
    return { decision: 'allow' };
  }

  const clean = options.isWorkingTreeClean
    ? options.isWorkingTreeClean(rootDir)
    : isWorkingTreeClean(rootDir);
  if (!clean) {
    return { decision: 'allow' };
  }

  return {
    decision: 'continue',
    reason: `🔄 [SVCS STOP GATE] Git HEAD (${headSHA.slice(0, 7)}) is ahead of .svcs/bridge_state.json (${String(bridge.last_synced_sha).slice(0, 7)}) and the working tree is clean. Run .\\.svcs\\bin\\svcs.exe sync before finishing.`
  };
}

function readStdinJson() {
  try {
    const raw = fs.readFileSync(0, 'utf8').trim();
    if (!raw) return {};
    return JSON.parse(raw);
  } catch {
    return {};
  }
}

function main() {
  const eventArg = String(process.argv[2] || '').toLowerCase();
  const payload = readStdinJson();

  let response = {};
  if (eventArg === 'session-start' || eventArg === 'sessionstart') {
    response = handleSessionStart(payload);
  } else if (eventArg === 'pre-tool-use' || eventArg === 'pretooluse') {
    response = handlePreToolUse(payload);
  } else if (eventArg === 'stop') {
    response = handleStop(payload);
  } else {
    response = { decision: 'allow' };
  }

  process.stdout.write(JSON.stringify(response) + '\n');
}

if (require.main === module) {
  main();
}

module.exports = {
  handleSessionStart,
  handlePreToolUse,
  handleStop,
  countOpenNamespaces,
  listOpenNamespaces,
  readBridgeState
};
