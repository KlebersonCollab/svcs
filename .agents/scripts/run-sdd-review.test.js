const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { detectTestCommand } = require('./run-sdd-review.js');

function withTempDir(fn) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sdd-review-test-'));
  try {
    fn(dir);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

test('AC-3: detectTestCommand prefers npm test so Node.js repositories remain unaffected', () => {
  withTempDir((dir) => {
    fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify({ scripts: { test: 'node --test' } }));
    fs.writeFileSync(path.join(dir, 'go.mod'), 'module example.com/test\n');
    assert.equal(detectTestCommand(dir), 'npm test');
  });
});

test('AC-1: detectTestCommand selects svcs-dev.ps1 on win32 or go test for Go repos without package.json', () => {
  withTempDir((dir) => {
    fs.writeFileSync(path.join(dir, 'go.mod'), 'module example.com/test\n');
    fs.mkdirSync(path.join(dir, 'scripts'), { recursive: true });
    fs.writeFileSync(path.join(dir, 'scripts', 'svcs-dev.ps1'), '# stub');
    const cmd = detectTestCommand(dir);
    if (process.platform === 'win32') {
      assert.equal(cmd, 'powershell -NoProfile -ExecutionPolicy Bypass -File scripts/svcs-dev.ps1 -Task test');
    } else {
      assert.equal(cmd, 'go test -count=1 ./...');
    }
  });
});

test('detectTestCommand uses go test when go.mod exists without svcs-dev.ps1', () => {
  withTempDir((dir) => {
    fs.writeFileSync(path.join(dir, 'go.mod'), 'module example.com/test\n');
    assert.equal(detectTestCommand(dir), 'go test -count=1 ./...');
  });
});
