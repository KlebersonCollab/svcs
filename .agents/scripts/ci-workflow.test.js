const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const WORKFLOW_PATH = path.resolve(__dirname, '..', '..', '.github', 'workflows', 'ci.yml');

test('AC-1 & AC-3: ci.yml exists with least-privilege permissions and push/PR triggers', () => {
  assert.equal(fs.existsSync(WORKFLOW_PATH), true, 'Expected .github/workflows/ci.yml to exist');
  const content = fs.readFileSync(WORKFLOW_PATH, 'utf8');

  assert.match(content, /on:\s*\r?\n\s*push:/);
  assert.match(content, /pull_request:/);
  assert.match(content, /permissions:\s*\r?\n\s*contents:\s*read/);
});

test('AC-1: ci.yml defines Go CGO matrix across ubuntu-latest and windows-latest', () => {
  const content = fs.readFileSync(WORKFLOW_PATH, 'utf8');

  assert.match(content, /ubuntu-latest/);
  assert.match(content, /windows-latest/);
  assert.match(content, /CGO_ENABLED:\s*['"]?1['"]?/);
  assert.match(content, /go test -count=1 \.\/\.\.\./);
  assert.match(content, /go build .*\.\/cmd\/svcs/);
});

test('AC-2: ci.yml runs Node.js tests, Python SDK tests, and SDD integrity sensor', () => {
  const content = fs.readFileSync(WORKFLOW_PATH, 'utf8');

  assert.match(content, /node --test/);
  assert.match(content, /svcs-hook\.test\.js/);
  assert.match(content, /run-sdd-review\.test\.js/);
  assert.match(content, /ci-workflow\.test\.js/);
  assert.match(content, /python -m unittest discover -s plugins\/python-sdk -p "test_\*\.py"/);
  assert.match(content, /node \.agents\/scripts\/verify-sdd-integrity\.js/);
});
