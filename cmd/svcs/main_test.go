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
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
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
			wantOut:  "Commands: init, sync, serve, ui, status, query, verify, version, help",
		},
		{
			name:     "status help flag",
			args:     []string{"status", "--help"},
			wantCode: 0,
			wantOut:  "data-dir",
		},
		{
			name:     "query help flag",
			args:     []string{"query", "--help"},
			wantCode: 0,
			wantOut:  "depth",
		},
		{
			name:     "verify help flag",
			args:     []string{"verify", "--help"},
			wantCode: 0,
			wantOut:  "source-dir",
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
	res, err := host.Call(ctx, "ping", nil, 10*time.Second)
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

func TestCLIStatusQueryVerify(t *testing.T) {
	ctx := context.Background()
	repoDir := t.TempDir()
	dataDir := filepath.Join(repoDir, ".svcs")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir dataDir: %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dataDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer func() { _ = st.Close() }()

	symA, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:      "Alpha",
		Kind:      "func",
		Language:  "go",
		FilePath:  "a.go",
		StartLine: 10,
		EndLine:   20,
	})
	if err != nil {
		t.Fatalf("UpsertSymbol Alpha: %v", err)
	}
	symB, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:      "Beta",
		Kind:      "func",
		Language:  "go",
		FilePath:  "b.go",
		StartLine: 5,
		EndLine:   12,
	})
	if err != nil {
		t.Fatalf("UpsertSymbol Beta: %v", err)
	}
	if err := st.AddEdge(ctx, store.Edge{FromID: symA.ID, ToID: symB.ID, Kind: store.EdgeCalls}); err != nil {
		t.Fatalf("AddEdge: %v", err)
	}

	mgr, err := namespace.OpenManager(ctx, filepath.Join(dataDir, "namespaces.db"), st)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	if _, err := mgr.Fork(ctx, "intent-1", ""); err != nil {
		t.Fatalf("Fork intent-1: %v", err)
	}

	bs := []byte(`{"last_synced_sha":"deadbeef","last_changeset_id":"cs-1"}`)
	if err := os.WriteFile(filepath.Join(dataDir, "bridge_state.json"), bs, 0o644); err != nil {
		t.Fatalf("write bridge_state.json: %v", err)
	}

	// Close stores before invoking CLI commands so SQLite locks are clean on Windows.
	_ = mgr.Close()
	_ = st.Close()

	t.Run("status human and json", func(t *testing.T) {
		var out bytes.Buffer
		if code := run([]string{"status", "--data-dir", dataDir}, &out); code != 0 {
			t.Fatalf("status code = %d, want 0; out=%s", code, out.String())
		}
		if !strings.Contains(out.String(), "intent-1") || !strings.Contains(out.String(), "deadbeef") {
			t.Fatalf("unexpected status output: %s", out.String())
		}

		out.Reset()
		if code := run([]string{"status", "--data-dir", dataDir, "--json"}, &out); code != 0 {
			t.Fatalf("status --json code = %d, want 0; out=%s", code, out.String())
		}
		var parsed struct {
			DataDir     string `json:"data_dir"`
			BridgeState *struct {
				LastSyncedSHA string `json:"last_synced_sha"`
			} `json:"bridge_state"`
			Namespaces []namespace.Namespace `json:"namespaces"`
		}
		if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
			t.Fatalf("unmarshal status json: %v; raw=%s", err, out.String())
		}
		if parsed.BridgeState == nil || parsed.BridgeState.LastSyncedSHA != "deadbeef" {
			t.Fatalf("unexpected bridge_state in json: %+v", parsed.BridgeState)
		}
		if len(parsed.Namespaces) != 1 || parsed.Namespaces[0].IntentID != "intent-1" {
			t.Fatalf("unexpected namespaces in json: %+v", parsed.Namespaces)
		}

		out.Reset()
		if code := run([]string{"status", "--unknown-flag"}, &out); code != 2 {
			t.Fatalf("status bad flag code = %d, want 2", code)
		}
	})

	t.Run("query missing arg, human, json, and not found", func(t *testing.T) {
		var out bytes.Buffer
		if code := run([]string{"query", "--data-dir", dataDir}, &out); code != 2 {
			t.Fatalf("query missing arg code = %d, want 2; out=%s", code, out.String())
		}

		out.Reset()
		if code := run([]string{"query", "--data-dir", dataDir, "--depth", "1", "Alpha"}, &out); code != 0 {
			t.Fatalf("query Alpha code = %d, want 0; out=%s", code, out.String())
		}
		if !strings.Contains(out.String(), "Alpha") || !strings.Contains(out.String(), "Beta") {
			t.Fatalf("unexpected query output: %s", out.String())
		}

		out.Reset()
		if code := run([]string{"query", "--data-dir", dataDir, "--json", "Alpha"}, &out); code != 0 {
			t.Fatalf("query --json code = %d, want 0; out=%s", code, out.String())
		}
		var sub struct {
			RootIDs []string       `json:"RootIDs"`
			Symbols []store.Symbol `json:"Symbols"`
			Edges   []store.Edge   `json:"Edges"`
		}
		if err := json.Unmarshal(out.Bytes(), &sub); err != nil {
			t.Fatalf("unmarshal query json: %v; raw=%s", err, out.String())
		}
		if len(sub.RootIDs) != 1 || len(sub.Symbols) != 2 || len(sub.Edges) != 1 {
			t.Fatalf("unexpected subgraph: %+v", sub)
		}

		out.Reset()
		if code := run([]string{"query", "--data-dir", dataDir, "DoesNotExist"}, &out); code != 1 {
			t.Fatalf("query missing symbol code = %d, want 1; out=%s", code, out.String())
		}
	})

	t.Run("verify missing arg, human, json, and not found", func(t *testing.T) {
		var out bytes.Buffer
		if code := run([]string{"verify", "--data-dir", dataDir}, &out); code != 2 {
			t.Fatalf("verify missing arg code = %d, want 2; out=%s", code, out.String())
		}

		out.Reset()
		if code := run([]string{"verify", "--data-dir", dataDir, "--source-dir", repoDir, "intent-1"}, &out); code != 0 {
			t.Fatalf("verify intent-1 code = %d, want 0; out=%s", code, out.String())
		}
		if !strings.Contains(out.String(), "Intent: intent-1") || !strings.Contains(out.String(), "ExitCode: 0") {
			t.Fatalf("unexpected verify output: %s", out.String())
		}

		out.Reset()
		if code := run([]string{"verify", "--data-dir", dataDir, "--source-dir", repoDir, "--json", "intent-1"}, &out); code != 0 {
			t.Fatalf("verify --json code = %d, want 0; out=%s", code, out.String())
		}
		var proof struct {
			IntentID     string `json:"intent_id"`
			ExitCode     int    `json:"exit_code"`
			OutputSHA256 string `json:"output_sha256"`
		}
		if err := json.Unmarshal(out.Bytes(), &proof); err != nil {
			t.Fatalf("unmarshal verify json: %v; raw=%s", err, out.String())
		}
		if proof.IntentID != "intent-1" || proof.ExitCode != 0 || proof.OutputSHA256 == "" {
			t.Fatalf("unexpected proof json: %+v", proof)
		}

		out.Reset()
		if code := run([]string{"verify", "--data-dir", dataDir, "--source-dir", repoDir, "missing-intent"}, &out); code != 1 {
			t.Fatalf("verify missing intent code = %d, want 1; out=%s", code, out.String())
		}
	})
}
