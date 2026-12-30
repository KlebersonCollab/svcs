'use strict';

const { describe, it } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { DatabaseSync } = require('node:sqlite');

const {
  handleSessionStart,
  handlePreToolUse,
  handleStop,
  countOpenNamespaces
} = require('./svcs-hook.js');

function makeTempRepo({ withDB = true, lastSyncedSHA = 'aaa1111', openNamespaces = [] } = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'svcs-hook-test-'));
  const svcsDir = path.join(dir, '.svcs');
  fs.mkdirSync(svcsDir, { recursive: true });

  if (withDB) {
    fs.writeFileSync(path.join(svcsDir, 'svcs.db'), '');
  }
  if (lastSyncedSHA !== null) {
    fs.writeFileSync(
      path.join(svcsDir, 'bridge_state.json'),
      JSON.stringify({ last_synced_sha: lastSyncedSHA })
    );
  }
  if (openNamespaces.length > 0) {
    const db = new DatabaseSync(path.join(svcsDir, 'namespaces.db'));
    db.exec(`
      CREATE TABLE IF NOT EXISTS namespaces (
        intent_id TEXT PRIMARY KEY,
        base_changeset_id TEXT NOT NULL DEFAULT '',
        created_at TEXT NOT NULL
      );
    `);
    const stmt = db.prepare('INSERT INTO namespaces (intent_id, base_changeset_id, created_at) VALUES (?, ?, ?)');
    for (const id of openNamespaces) {
      stmt.run(id, '', new Date().toISOString());
    }
    db.close();
  }

  return dir;
}

describe('svcs-hook', () => {
  it('AC-1: SessionStart injects imperative SVCS MCP workflow when .svcs/svcs.db exists', () => {
    const repoDir = makeTempRepo({ withDB: true, lastSyncedSHA: 'abc123456789' });
    try {
      const res = handleSessionStart(
        { workspacePaths: [repoDir] },
        { getGitHead: () => 'def987654321' }
      );
      assert.ok(Array.isArray(res.injectSteps));
      assert.equal(res.injectSteps.length, 1);
      const msg = res.injectSteps[0].systemMessage.systemMessage;
      assert.match(msg, /graph_query/);
      assert.match(msg, /namespace_fork/);
      assert.match(msg, /symbol_patch/);
      assert.match(msg, /symbol_delete/);
      assert.match(msg, /merge_simulate/);
      assert.match(msg, /namespace_verify/);
      assert.match(msg, /namespace_list/);
      assert.match(msg, /namespace_discard/);
      assert.match(msg, /namespace_commit/);
      assert.match(msg, /history_why/);
      assert.match(msg, /plugin_call/);
      assert.match(msg, /svcs\.exe sync/);
    } finally {
      fs.rmSync(repoDir, { recursive: true, force: true });
    }
  });

  it('AC-1: SessionStart returns empty injectSteps when .svcs/svcs.db is missing', () => {
    const repoDir = makeTempRepo({ withDB: false, lastSyncedSHA: null });
    try {
      const res = handleSessionStart({ workspacePaths: [repoDir] });
      assert.deepEqual(res, {});
    } finally {
      fs.rmSync(repoDir, { recursive: true, force: true });
    }
  });

  it('AC-2: PreToolUse denies git commit when open Intent Namespaces exist', () => {
    const repoDir = makeTempRepo({ openNamespaces: ['feat-auth-patch'] });
    try {
      assert.equal(countOpenNamespaces(repoDir), 1);
      const res = handlePreToolUse({
        workspacePaths: [repoDir],
        toolCall: {
          name: 'run_command',
          args: { CommandLine: 'git add . && git commit -m "test"' }
        }
      });
      assert.equal(res.decision, 'deny');
      assert.match(res.reason, /feat-auth-patch|Intent Namespace/i);
    } finally {
      fs.rmSync(repoDir, { recursive: true, force: true });
    }
  });

  it('AC-2: PreToolUse allows git commit when no open Intent Namespaces exist and allows non-commit commands', () => {
    const repoDir = makeTempRepo({ openNamespaces: [] });
    try {
      const resCommit = handlePreToolUse({
        workspacePaths: [repoDir],
        toolCall: { name: 'run_command', args: { CommandLine: 'git commit -m "ok"' } }
      });
      assert.equal(resCommit.decision, 'allow');

      const resStatus = handlePreToolUse({
        workspacePaths: [repoDir],
        toolCall: { name: 'run_command', args: { CommandLine: 'git status' } }
      });
      assert.equal(resStatus.decision, 'allow');
    } finally {
      fs.rmSync(repoDir, { recursive: true, force: true });
    }
  });

  it('AC-3: Stop returns continue when HEAD is ahead of last_synced_sha and working tree is clean', () => {
    const repoDir = makeTempRepo({ lastSyncedSHA: '1111111' });
    try {
      const res = handleStop(
        { workspacePaths: [repoDir], terminationReason: 'NO_TOOL_CALL', executionNum: 1 },
        { getGitHead: () => '2222222', isWorkingTreeClean: () => true }
      );
      assert.equal(res.decision, 'continue');
      assert.match(res.reason, /svcs\.exe sync/);
    } finally {
      fs.rmSync(repoDir, { recursive: true, force: true });
    }
  });

  it('AC-3: Stop returns allow when executionNum > 1, HEAD matches, or working tree is dirty', () => {
    const repoDir = makeTempRepo({ lastSyncedSHA: '1111111' });
    try {
      const resLoop = handleStop(
        { workspacePaths: [repoDir], terminationReason: 'NO_TOOL_CALL', executionNum: 2 },
        { getGitHead: () => '2222222', isWorkingTreeClean: () => true }
      );
      assert.equal(resLoop.decision, 'allow');

      const resSynced = handleStop(
        { workspacePaths: [repoDir], terminationReason: 'NO_TOOL_CALL', executionNum: 1 },
        { getGitHead: () => '1111111', isWorkingTreeClean: () => true }
      );
      assert.equal(resSynced.decision, 'allow');

      const resDirty = handleStop(
        { workspacePaths: [repoDir], terminationReason: 'NO_TOOL_CALL', executionNum: 1 },
        { getGitHead: () => '2222222', isWorkingTreeClean: () => false }
      );
      assert.equal(resDirty.decision, 'allow');
    } finally {
      fs.rmSync(repoDir, { recursive: true, force: true });
    }
  });

  it('AC-1/AC-2 (feat-23): PreToolUse denies edit_file/write_file on supported code without open namespace, allows non-code and active-namespace edits', () => {
    const repoNoNs = makeTempRepo({ withDB: true, openNamespaces: [] });
    try {
      const resDenied = handlePreToolUse({
        workspacePaths: [repoNoNs],
        toolCall: { name: 'edit_file', args: { Path: path.join(repoNoNs, 'internal', 'mcp', 'tools.go') } }
      });
      assert.equal(resDenied.decision, 'deny');
      assert.match(resDenied.reason, /namespace_fork|graph_query/i);

      const resMarkdown = handlePreToolUse({
        workspacePaths: [repoNoNs],
        toolCall: { name: 'write_file', args: { Path: path.join(repoNoNs, 'README.md') } }
      });
      assert.equal(resMarkdown.decision, 'allow');
    } finally {
      fs.rmSync(repoNoNs, { recursive: true, force: true });
    }

    const repoWithNs = makeTempRepo({ withDB: true, openNamespaces: ['feat-x'] });
    try {
      const resAllowed = handlePreToolUse({
        workspacePaths: [repoWithNs],
        toolCall: { name: 'edit_file', args: { Path: path.join(repoWithNs, 'app.py') } }
      });
      assert.equal(resAllowed.decision, 'allow');
    } finally {
      fs.rmSync(repoWithNs, { recursive: true, force: true });
    }
  });
});
