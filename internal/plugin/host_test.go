package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func findPython(t *testing.T) string {
	t.Helper()
	for _, bin := range []string{"python", "python3"} {
		if p, err := exec.LookPath(bin); err == nil {
			if err := exec.Command(p, "--version").Run(); err == nil {
				return p
			}
		}
	}
	t.Skip("python interpreter not found in PATH")
	return ""
}

func TestPythonPluginEchoAndLint(t *testing.T) {
	py := findPython(t)
	sdkDir, err := filepath.Abs(filepath.Join("..", "..", "plugins", "python-sdk"))
	if err != nil {
		t.Fatalf("abs sdk dir: %v", err)
	}

	script := `
import sys
sys.path.insert(0, sys.argv[1])
from svcs_plugin import SVCSPlugin

plugin = SVCSPlugin("demo-linter")

@plugin.method("semantic_lint")
def semantic_lint(params):
    code = params.get("code", "")
    issues = []
    if "TODO" in code:
        issues.append({"severity": "warning", "message": "TODO found"})
    return {"issues": issues, "ok": len(issues) == 0}

plugin.serve_stdio()
`

	ctx := context.Background()
	host, err := Start(ctx, py, "-u", "-c", script, sdkDir)
	if err != nil {
		t.Fatalf("Start plugin: %v", err)
	}
	defer func() { _ = host.Close() }()

	raw, err := host.Call(ctx, "semantic_lint", map[string]any{"code": "def f(): pass # TODO"}, 10*time.Second)
	if err != nil {
		t.Fatalf("Call semantic_lint: %v", err)
	}

	var res struct {
		OK     bool `json:"ok"`
		Issues []struct {
			Severity string `json:"severity"`
			Message  string `json:"message"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal result %q: %v", string(raw), err)
	}
	if res.OK || len(res.Issues) != 1 || res.Issues[0].Message != "TODO found" {
		t.Fatalf("unexpected lint result: %+v", res)
	}
}

func TestPluginTimeoutRecovery(t *testing.T) {
	py := findPython(t)
	hangScript := `
import sys, time
sys.stdin.readline()
time.sleep(10)
`
	ctx := context.Background()
	host, err := Start(ctx, py, "-u", "-c", hangScript)
	if err != nil {
		t.Fatalf("Start hanging plugin: %v", err)
	}
	defer func() { _ = host.Close() }()

	_, err = host.Call(ctx, "semantic_lint", map[string]any{}, 200*time.Millisecond)
	if !errors.Is(err, ErrPluginTimeout) {
		t.Fatalf("expected ErrPluginTimeout, got %v", err)
	}
}

func TestPluginCrashRecovery(t *testing.T) {
	py := findPython(t)
	crashScript := `
import sys
sys.stdin.readline()
sys.exit(1)
`
	ctx := context.Background()
	host, err := Start(ctx, py, "-u", "-c", crashScript)
	if err != nil {
		t.Fatalf("Start crashing plugin: %v", err)
	}
	defer func() { _ = host.Close() }()

	_, err = host.Call(ctx, "semantic_lint", map[string]any{}, 10*time.Second)
	if !errors.Is(err, ErrPluginCrashed) {
		t.Fatalf("expected ErrPluginCrashed, got %v", err)
	}
}

func TestPluginInvalidTimeout(t *testing.T) {
	py := findPython(t)
	host, err := Start(context.Background(), py, "-u", "-c", "import sys; sys.stdin.read()")
	if err != nil {
		t.Fatalf("Start plugin: %v", err)
	}
	defer func() { _ = host.Close() }()

	_, err = host.Call(context.Background(), "ping", nil, 0)
	if !errors.Is(err, ErrInvalidTimeout) {
		t.Fatalf("expected ErrInvalidTimeout, got %v", err)
	}
}

func TestPluginStderrAndRespawnAfterTimeout(t *testing.T) {
	py := findPython(t)
	script := `
import json, sys, time
for line in sys.stdin:
    req = json.loads(line)
    if req.get("method") == "hang":
        sys.stderr.write("plugin hanging on purpose\n")
        sys.stderr.flush()
        time.sleep(5)
    else:
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": req["id"], "result": {"ok": True}}) + "\n")
        sys.stdout.flush()
`
	ctx := context.Background()
	host, err := Start(ctx, py, "-u", "-c", script)
	if err != nil {
		t.Fatalf("Start plugin: %v", err)
	}
	defer func() { _ = host.Close() }()

	// Warm up the Python subprocess before testing the tight hang timeout so
	// cold-start latency on slower Windows CI runners cannot race stderr capture.
	if _, err := host.Call(ctx, "ping", nil, 10*time.Second); err != nil {
		t.Fatalf("warmup ping: %v", err)
	}

	_, err = host.Call(ctx, "hang", nil, 500*time.Millisecond)
	if !errors.Is(err, ErrPluginTimeout) {
		t.Fatalf("expected ErrPluginTimeout, got %v", err)
	}
	if !strings.Contains(err.Error(), "plugin hanging on purpose") && !strings.Contains(host.Stderr(), "plugin hanging on purpose") {
		t.Fatalf("expected stderr capture, got err=%v stderr=%q", err, host.Stderr())
	}

	raw, err := host.Call(ctx, "ping", nil, 10*time.Second)
	if err != nil {
		t.Fatalf("expected automatic respawn on subsequent Call, got %v", err)
	}
	var res struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(raw, &res); err != nil || !res.OK {
		t.Fatalf("unexpected respawned response: %s (%v)", string(raw), err)
	}
}
