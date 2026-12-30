package bridge_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/bridge"
)

func TestInitInstallsDefaultHooksAndPreservesCleanStatus(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("bridge.Init error = %v", err)
	}

	hookScriptPath := filepath.Join(dir, ".agents", "scripts", "svcs-hook.js")
	if _, err := os.Stat(hookScriptPath); err != nil {
		t.Fatalf("expected %s to exist: %v", hookScriptPath, err)
	}

	hooksJSONPath := filepath.Join(dir, ".agents", "hooks.json")
	raw, err := os.ReadFile(hooksJSONPath)
	if err != nil {
		t.Fatalf("read hooks.json: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal hooks.json: %v", err)
	}
	for _, key := range []string{"svcs-workflow-gate", "svcs-namespace-commit-gate", "svcs-sync-stop-gate"} {
		if _, ok := parsed[key]; !ok {
			t.Fatalf("expected %q in .agents/hooks.json, got %v", key, parsed)
		}
	}

	if status := runGit(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("expected clean git status after svcs init, got %q", status)
	}
}

func TestInitMergesExistingHooksJSON(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeRepoFile(t, dir, "main.go", "package main\nfunc Hello() {}\n")
	writeRepoFile(t, dir, ".agents/hooks.json", `{
  "custom-user-gate": {
    "enabled": true,
    "SessionStart": [{"type": "command", "command": "echo custom", "timeout": 5}]
  }
}
`)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{}); err != nil {
		t.Fatalf("bridge.Init error = %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, ".agents", "hooks.json"))
	if err != nil {
		t.Fatalf("read hooks.json: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal hooks.json: %v", err)
	}
	for _, key := range []string{"custom-user-gate", "svcs-workflow-gate", "svcs-namespace-commit-gate", "svcs-sync-stop-gate"} {
		if _, ok := parsed[key]; !ok {
			t.Fatalf("expected %q in merged .agents/hooks.json", key)
		}
	}
}

func TestInitNoHooksSkipsAgentHooks(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeRepoFile(t, dir, "main.go", "package main\nfunc Hello() {}\n")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{NoHooks: true}); err != nil {
		t.Fatalf("bridge.Init error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("expected .agents not to be created when NoHooks=true, got err=%v", err)
	}
}
