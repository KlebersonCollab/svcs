package bridge_test

import (
	"context"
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
