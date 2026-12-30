package bridge_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/bridge"
	"github.com/kleber/svcs/internal/store"
)

func initTestGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "svcs@example.com")
	runGit(t, dir, "config", "user.name", "SVCS Test")

	writeRepoFile(t, dir, "billing.go", "package billing\n\nfunc CalculateTax(v float64) float64 {\n\treturn v * 0.1\n}\n")
	writeRepoFile(t, dir, "test_billing.py", "def test_calculate_tax():\n    assert CalculateTax(100) == 10\n")

	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "initial commit")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func writeRepoFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func TestInitGitRepoIngestionAndExclude(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	res, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true})
	if err != nil {
		t.Fatalf("bridge.Init error = %v", err)
	}
	if res.IndexedFiles != 2 {
		t.Fatalf("IndexedFiles = %d, want 2", res.IndexedFiles)
	}
	if res.HeadSHA == "" {
		t.Fatal("expected non-empty HeadSHA")
	}

	excludeData, err := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read .git/info/exclude: %v", err)
	}
	if !strings.Contains(string(excludeData), ".svcs/") {
		t.Fatalf("expected .svcs/ in .git/info/exclude, got %q", string(excludeData))
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	syms, err := st.FindSymbolsByName(ctx, "CalculateTax")
	if err != nil || len(syms) != 1 {
		t.Fatalf("expected CalculateTax in store, got %+v (err=%v)", syms, err)
	}

	// git status --porcelain must remain clean after svcs init.
	status := runGit(t, dir, "status", "--porcelain")
	if status != "" {
		t.Fatalf("expected clean git status after svcs init, got %q", status)
	}
}

func TestInitNonGitDirRejected(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	_, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true})
	if !errors.Is(err, bridge.ErrNotAGitRepo) {
		t.Fatalf("expected ErrNotAGitRepo, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".svcs")); !os.IsNotExist(statErr) {
		t.Fatalf("expected .svcs not to be created on rejection")
	}
}

func TestInitNonGitRespectsGitignoreAndSvcsignore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	writeRepoFile(t, dir, ".gitignore", "__pycache__/\n*.pyc\ndist/\n!dist/keep.go\n")
	writeRepoFile(t, dir, ".svcsignore", "fixtures/\n")
	writeRepoFile(t, dir, "main.go", "package main\nfunc MainFn() {}\n")
	writeRepoFile(t, dir, "__pycache__/ignored.py", "def IgnoredPy():\n    pass\n")
	writeRepoFile(t, dir, "fixtures/sample.go", "package fixtures\nfunc FixtureFn() {}\n")
	writeRepoFile(t, dir, "dist/keep.go", "package dist\nfunc KeepFn() {}\n")

	res, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: false})
	if err != nil {
		t.Fatalf("Init error = %v", err)
	}
	if res.IndexedFiles != 2 {
		t.Fatalf("IndexedFiles = %d, want 2 (main.go and dist/keep.go)", res.IndexedFiles)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	if syms, _ := st.FindSymbolsByName(ctx, "IgnoredPy"); len(syms) != 0 {
		t.Fatalf("expected IgnoredPy to be ignored")
	}
	if syms, _ := st.FindSymbolsByName(ctx, "FixtureFn"); len(syms) != 0 {
		t.Fatalf("expected FixtureFn to be ignored")
	}
	if syms, _ := st.FindSymbolsByName(ctx, "KeepFn"); len(syms) != 1 {
		t.Fatalf("expected KeepFn to be indexed, got %d", len(syms))
	}
}

func TestInitPrunesStaleFilesFromExistingDB(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	writeRepoFile(t, dir, "old.go", "package billing\n\nfunc OldFn() int { return 7 }\n")
	runGit(t, dir, "add", "old.go")
	runGit(t, dir, "commit", "-m", "add old.go")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("first Init error = %v", err)
	}

	runGit(t, dir, "rm", "old.go")
	runGit(t, dir, "commit", "-m", "remove old.go")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("second Init error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	if syms, err := st.FindSymbolsByName(ctx, "OldFn"); err != nil || len(syms) != 0 {
		t.Fatalf("expected OldFn to be pruned on re-init, got %+v (err=%v)", syms, err)
	}
}

func TestInitPreservesLastChangeSetIDOnReinit(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("first Init error = %v", err)
	}

	statePath := filepath.Join(dir, ".svcs", "bridge_state.json")
	stateBytes, err := json.MarshalIndent(map[string]string{
		"last_synced_sha":   "oldsha",
		"last_changeset_id": "cs_keep_me",
	}, "", "  ")
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	if err := os.WriteFile(statePath, stateBytes, 0o644); err != nil {
		t.Fatalf("write bridge_state.json: %v", err)
	}

	res, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true})
	if err != nil {
		t.Fatalf("second Init error = %v", err)
	}

	updatedBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read bridge_state.json: %v", err)
	}
	var got struct {
		LastSyncedSHA   string `json:"last_synced_sha"`
		LastChangeSetID string `json:"last_changeset_id"`
	}
	if err := json.Unmarshal(updatedBytes, &got); err != nil {
		t.Fatalf("unmarshal bridge_state.json: %v", err)
	}
	if got.LastChangeSetID != "cs_keep_me" {
		t.Fatalf("LastChangeSetID = %q, want %q", got.LastChangeSetID, "cs_keep_me")
	}
	if got.LastSyncedSHA != res.HeadSHA {
		t.Fatalf("LastSyncedSHA = %q, want %q", got.LastSyncedSHA, res.HeadSHA)
	}
}

func TestInitGitModeRespectsSvcsignore(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	writeRepoFile(t, dir, ".svcsignore", "ignored_dir/\n")
	writeRepoFile(t, dir, "ignored_dir/secret.go", "package ignored\n\nfunc SecretIgnoredFn() {}\n")
	runGit(t, dir, "add", ".svcsignore", "ignored_dir/secret.go")
	runGit(t, dir, "commit", "-m", "add svcsignore and tracked ignored file")

	res, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true})
	if err != nil {
		t.Fatalf("Init error = %v", err)
	}
	if res.IndexedFiles != 2 {
		t.Fatalf("IndexedFiles = %d, want 2 (billing.go and test_billing.py)", res.IndexedFiles)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	if syms, err := st.FindSymbolsByName(ctx, "SecretIgnoredFn"); err != nil || len(syms) != 0 {
		t.Fatalf("expected SecretIgnoredFn to be ignored in Git mode, got %+v (err=%v)", syms, err)
	}
}

func TestInitExcludeChecksExactLines(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	excludePath := filepath.Join(dir, ".git", "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(excludePath), 0o755); err != nil {
		t.Fatalf("mkdir .git/info: %v", err)
	}
	// Comment contains ".svcs/" as a substring, which must NOT satisfy the exclude check.
	if err := os.WriteFile(excludePath, []byte("# .svcs/ is commented out\n"), 0o644); err != nil {
		t.Fatalf("write exclude: %v", err)
	}

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	data, err := os.ReadFile(excludePath)
	if err != nil {
		t.Fatalf("read exclude: %v", err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	foundExact := false
	for _, line := range lines {
		if strings.TrimSpace(line) == ".svcs/" {
			foundExact = true
			break
		}
	}
	if !foundExact {
		t.Fatalf("expected exact line .svcs/ in .git/info/exclude, got:\n%s", string(data))
	}
}
