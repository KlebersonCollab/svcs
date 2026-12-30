package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIHelpAndVersion(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{
			name:     "help flag",
			args:     []string{"--help"},
			wantCode: 0,
			wantOut:  "svcs",
		},
		{
			name:     "version command",
			args:     []string{"version"},
			wantCode: 0,
			wantOut:  "svcs v",
		},
		{
			name:     "ui help flag",
			args:     []string{"ui", "--help"},
			wantCode: 0,
			wantOut:  "Listen address for SVCS Cockpit UI",
		},
		{
			name:     "init help flag",
			args:     []string{"init", "--help"},
			wantCode: 0,
			wantOut:  "no-hooks",
		},
		{
			name:     "sync help flag",
			args:     []string{"sync", "--help"},
			wantCode: 0,
			wantOut:  "allow-unverified",
		},
		{
			name:     "serve help flag",
			args:     []string{"serve", "--help"},
			wantCode: 0,
			wantOut:  "config.json",
		},
		{
			name:     "unknown command",
			args:     []string{"unknown-cmd"},
			wantCode: 1,
			wantOut:  "unknown command",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			code := run(tc.args, &out)
			if code != tc.wantCode {
				t.Fatalf("run(%v) code = %d, want %d; output=%q", tc.args, code, tc.wantCode, out.String())
			}
			if !strings.Contains(out.String(), tc.wantOut) {
				t.Fatalf("run(%v) output = %q, want substring %q", tc.args, out.String(), tc.wantOut)
			}
		})
	}
}

func TestStartConfiguredPlugins(t *testing.T) {
	py := ""
	for _, bin := range []string{"python", "python3"} {
		if p, err := exec.LookPath(bin); err == nil {
			if err := exec.Command(p, "--version").Run(); err == nil {
				py = p
				break
			}
		}
	}
	if py == "" {
		t.Skip("python not found")
	}

	dataDir := t.TempDir()
	cfg := map[string]any{
		"plugins": []map[string]any{
			{
				"name":    "echo",
				"command": py,
				"args":    []string{"-u", "-c", "import json,sys\nfor l in sys.stdin:\n r=json.loads(l)\n print(json.dumps({'jsonrpc':'2.0','id':r['id'],'result':{'echo':r['method']}}),flush=True)"},
			},
		},
	}
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(dataDir, "config.json"), raw, 0o644); err != nil {
		t.Fatalf("write config.json: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hosts := startConfiguredPlugins(ctx, dataDir)
	defer func() {
		for _, h := range hosts {
			_ = h.Close()
		}
	}()

	host, ok := hosts["echo"]
	if !ok || host == nil {
		t.Fatalf("expected plugin 'echo' to be started, got %v", hosts)
	}
	res, err := host.Call(ctx, "ping", nil, 2*time.Second)
	if err != nil {
		t.Fatalf("Call ping: %v", err)
	}
	var parsed struct {
		Echo string `json:"echo"`
	}
	if err := json.Unmarshal(res, &parsed); err != nil || parsed.Echo != "ping" {
		t.Fatalf("unexpected plugin response: %s (%v)", string(res), err)
	}
}
