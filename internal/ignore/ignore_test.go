package ignore_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/ignore"
)

func TestLoadFromDirMissingFilesStillIgnoresGitAndSVCS(t *testing.T) {
	dir := t.TempDir()
	m, err := ignore.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir error = %v", err)
	}
	if !m.Match(".git", true) || !m.Match(".git/config", false) {
		t.Fatal("expected .git to be ignored")
	}
	if !m.Match(".svcs", true) || !m.Match(".svcs/svcs.db", false) {
		t.Fatal("expected .svcs to be ignored")
	}
	if m.Match("main.go", false) {
		t.Fatal("expected main.go not to be ignored")
	}
}

func TestMatcherGitignoreAndSvcsignoreRules(t *testing.T) {
	dir := t.TempDir()
	gitignore := `
# Python & Node caches
__pycache__/
*.pyc
node_modules/

# Build output with negated file
dist/
!dist/keep.go

# Negated temp file
*.tmp
!keep.tmp
`
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".svcsignore"), []byte("fixtures/\n"), 0o644); err != nil {
		t.Fatalf("write .svcsignore: %v", err)
	}

	m, err := ignore.LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir error = %v", err)
	}

	cases := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{path: "__pycache__", isDir: true, want: true},
		{path: "pkg/__pycache__/mod.cpython-311.pyc", isDir: false, want: true},
		{path: "app.pyc", isDir: false, want: true},
		{path: "node_modules", isDir: true, want: true},
		{path: "fixtures", isDir: true, want: true},
		{path: "fixtures/sample.go", isDir: false, want: true},
		{path: "drop.tmp", isDir: false, want: true},
		{path: "keep.tmp", isDir: false, want: false},
		{path: "dist/bundle.js", isDir: false, want: true},
		{path: "dist/keep.go", isDir: false, want: false},
		{path: "src/main.go", isDir: false, want: false},
	}

	for _, tc := range cases {
		if got := m.Match(tc.path, tc.isDir); got != tc.want {
			t.Errorf("Match(%q, %v) = %v, want %v", tc.path, tc.isDir, got, tc.want)
		}
	}
}
