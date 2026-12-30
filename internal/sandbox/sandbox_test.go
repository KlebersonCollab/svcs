package sandbox_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/sandbox"
	"github.com/kleber/svcs/internal/store"
)

func setupTestRepo(t *testing.T, billingTestSrc string) (string, store.Store, *namespace.Manager, store.Symbol) {
	t.Helper()
	ctx := context.Background()

	repoDir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("MkdirAll repo error = %v", err)
	}

	goMod := "module example.com/billing\n\ngo 1.21\n"
	billingSrc := `package billing

func CalculateTax(v float64) float64 {
	return v * 0.1
}

func Unrelated() int {
	return 42
}
`
	if err := os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "billing.go"), []byte(billingSrc), 0o644); err != nil {
		t.Fatalf("write billing.go error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "billing_test.go"), []byte(billingTestSrc), 0o644); err != nil {
		t.Fatalf("write billing_test.go error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# Billing\n"), 0o644); err != nil {
		t.Fatalf("write README.md error = %v", err)
	}

	dbDir := t.TempDir()
	st, err := store.OpenSQLite(ctx, filepath.Join(dbDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	syms, err := graph.IndexFile(ctx, st, "billing.go", []byte(billingSrc))
	if err != nil {
		t.Fatalf("IndexFile(billing.go) error = %v", err)
	}
	if _, err := graph.IndexFile(ctx, st, "billing_test.go", []byte(billingTestSrc)); err != nil {
		t.Fatalf("IndexFile(billing_test.go) error = %v", err)
	}

	var calcTax store.Symbol
	for _, s := range syms {
		if s.Name == "CalculateTax" {
			calcTax = s
			break
		}
	}
	if calcTax.ID == "" {
		t.Fatalf("CalculateTax symbol not found")
	}

	mgr, err := namespace.OpenManager(ctx, filepath.Join(dbDir, "ns.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	return repoDir, st, mgr, calcTax
}

func TestMaterializeWorkspace_HardlinkAndFallback(t *testing.T) {
	ctx := context.Background()
	testSrc := `package billing

import "testing"

func TestCalculateTax(t *testing.T) {
	if CalculateTax(100) != 10 {
		t.Fatalf("unexpected tax")
	}
}
`
	repoDir, _, mgr, calcTax := setupTestRepo(t, testSrc)

	if _, err := mgr.Fork(ctx, "intent-mat", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-mat", calcTax.ID, `func CalculateTax(v float64) float64 {
	return v * 0.25
}`); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	wsParent := t.TempDir()
	ws, err := sandbox.MaterializeWorkspace(ctx, mgr, "intent-mat", sandbox.MaterializeOptions{
		SourceDir:   repoDir,
		TempBaseDir: wsParent,
	})
	if err != nil {
		t.Fatalf("MaterializeWorkspace error = %v", err)
	}

	renderedBytes, err := os.ReadFile(filepath.Join(ws.RootDir, "billing.go"))
	if err != nil {
		t.Fatalf("read materialized billing.go error = %v", err)
	}
	if !strings.Contains(string(renderedBytes), "v * 0.25") {
		t.Fatalf("expected patched CalculateTax in materialized workspace, got:\n%s", string(renderedBytes))
	}

	readmeBytes, err := os.ReadFile(filepath.Join(ws.RootDir, "README.md"))
	if err != nil {
		t.Fatalf("read materialized README.md error = %v", err)
	}
	if string(readmeBytes) != "# Billing\n" {
		t.Fatalf("unexpected README.md content: %q", string(readmeBytes))
	}

	if err := ws.Cleanup(); err != nil {
		t.Fatalf("Cleanup error = %v", err)
	}
	if _, err := os.Stat(ws.RootDir); !os.IsNotExist(err) {
		t.Fatalf("expected workspace %s to be removed", ws.RootDir)
	}

	// Verify copy fallback path explicitly.
	wsCopy, err := sandbox.MaterializeWorkspace(ctx, mgr, "intent-mat", sandbox.MaterializeOptions{
		SourceDir:         repoDir,
		TempBaseDir:       wsParent,
		ForceCopyFallback: true,
	})
	if err != nil {
		t.Fatalf("MaterializeWorkspace(ForceCopyFallback) error = %v", err)
	}
	defer func() { _ = wsCopy.Cleanup() }()

	copyReadme, err := os.ReadFile(filepath.Join(wsCopy.RootDir, "README.md"))
	if err != nil {
		t.Fatalf("read copied README.md error = %v", err)
	}
	if string(copyReadme) != "# Billing\n" {
		t.Fatalf("unexpected copied README.md content: %q", string(copyReadme))
	}
}

func TestVerifyNamespace_ScopedExecutionAndProof(t *testing.T) {
	ctx := context.Background()
	// TestUnrelated intentionally fails if executed, proving scoped execution only runs TestCalculateTax.
	testSrc := `package billing

import "testing"

func TestCalculateTax(t *testing.T) {
	if CalculateTax(100) != 20 {
		t.Fatalf("expected 20, got %v", CalculateTax(100))
	}
}

func TestUnrelated(t *testing.T) {
	if Unrelated() != 999 {
		t.Fatalf("TestUnrelated should not have been executed")
	}
}
`
	repoDir, _, mgr, calcTax := setupTestRepo(t, testSrc)

	if _, err := mgr.Fork(ctx, "intent-ok", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-ok", calcTax.ID, `func CalculateTax(v float64) float64 {
	return v * 0.2
}`); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	wsParent := t.TempDir()
	proof, err := sandbox.VerifyNamespace(ctx, mgr, "intent-ok", sandbox.VerifyOptions{
		SourceDir:      repoDir,
		TempBaseDir:    wsParent,
		TimeoutSeconds: 30,
	})
	if err != nil {
		t.Fatalf("VerifyNamespace error = %v (output:\n%s)", err, proof.Output)
	}
	if proof.ExitCode != 0 {
		t.Fatalf("expected ExitCode=0, got %d", proof.ExitCode)
	}
	if len(proof.OutputSHA256) != 64 {
		t.Fatalf("expected 64-char SHA-256 hex digest, got %q", proof.OutputSHA256)
	}
	if len(proof.TestsRun) != 1 || proof.TestsRun[0] != "TestCalculateTax" {
		t.Fatalf("expected TestsRun=[TestCalculateTax], got %v", proof.TestsRun)
	}

	leftovers, err := os.ReadDir(wsParent)
	if err != nil {
		t.Fatalf("ReadDir wsParent error = %v", err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("expected 0 leftover workspace dirs, got %d", len(leftovers))
	}
}

func TestVerifyNamespace_FailingTestCleansWorkspace(t *testing.T) {
	ctx := context.Background()
	testSrc := `package billing

import "testing"

func TestCalculateTax(t *testing.T) {
	if CalculateTax(100) != 10 {
		t.Fatalf("expected 10, got %v", CalculateTax(100))
	}
}
`
	repoDir, _, mgr, calcTax := setupTestRepo(t, testSrc)

	if _, err := mgr.Fork(ctx, "intent-fail", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-fail", calcTax.ID, `func CalculateTax(v float64) float64 {
	return v * 0.99
}`); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	wsParent := t.TempDir()
	_, err := sandbox.VerifyNamespace(ctx, mgr, "intent-fail", sandbox.VerifyOptions{
		SourceDir:      repoDir,
		TempBaseDir:    wsParent,
		TimeoutSeconds: -1,
	})
	if !errors.Is(err, sandbox.ErrInvalidTimeout) {
		t.Fatalf("expected ErrInvalidTimeout, got %v", err)
	}

	proof, err := sandbox.VerifyNamespace(ctx, mgr, "intent-fail", sandbox.VerifyOptions{
		SourceDir:      repoDir,
		TempBaseDir:    wsParent,
		TimeoutSeconds: 30,
	})
	if !errors.Is(err, sandbox.ErrVerificationFailed) {
		t.Fatalf("expected ErrVerificationFailed, got %v", err)
	}
	if proof.ExitCode == 0 {
		t.Fatalf("expected non-zero ExitCode on failing test")
	}
	if len(proof.OutputSHA256) != 64 {
		t.Fatalf("expected SHA-256 digest even on failure, got %q", proof.OutputSHA256)
	}

	leftovers, err := os.ReadDir(wsParent)
	if err != nil {
		t.Fatalf("ReadDir wsParent error = %v", err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("expected 0 leftover workspace dirs after failure, got %d", len(leftovers))
	}
}

func TestMaterializeWorkspace_SkipsGitignoredFiles(t *testing.T) {
	ctx := context.Background()
	repoDir, _, mgr, _ := setupTestRepo(t, `package billing`)

	if err := os.WriteFile(filepath.Join(repoDir, ".gitignore"), []byte("node_modules/\n*.pyc\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, "node_modules", "pkg"), 0o755); err != nil {
		t.Fatalf("mkdir node_modules: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "node_modules", "pkg", "index.js"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write ignored js: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "cache.pyc"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write cache.pyc: %v", err)
	}

	if _, err := mgr.Fork(ctx, "intent-ignore", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	ws, err := sandbox.MaterializeWorkspace(ctx, mgr, "intent-ignore", sandbox.MaterializeOptions{
		SourceDir:   repoDir,
		TempBaseDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("MaterializeWorkspace error = %v", err)
	}
	defer ws.Cleanup()

	if _, err := os.Stat(filepath.Join(ws.RootDir, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("expected node_modules not to be materialized")
	}
	if _, err := os.Stat(filepath.Join(ws.RootDir, "cache.pyc")); !os.IsNotExist(err) {
		t.Fatalf("expected cache.pyc not to be materialized")
	}
	if _, err := os.Stat(filepath.Join(ws.RootDir, "billing.go")); err != nil {
		t.Fatalf("expected billing.go to be materialized: %v", err)
	}
}

func TestFindAffectedTests_KindTest(t *testing.T) {
	ctx := context.Background()
	repoDir, st, mgr, calcTax := setupTestRepo(t, `package billing`)

	customTest, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:        "should_calculate_tax",
		Kind:        "test",
		Language:    "rust",
		FilePath:    "tests/tax_test.rs",
		Signature:   "fn should_calculate_tax()",
		ContentHash: "hash_custom_test",
		Body:        "#[test] fn should_calculate_tax() {}",
	})
	if err != nil {
		t.Fatalf("UpsertSymbol error = %v", err)
	}
	if err := st.AddEdge(ctx, store.Edge{
		FromID: customTest.ID,
		ToID:   calcTax.ID,
		Kind:   store.EdgeVerifies,
	}); err != nil {
		t.Fatalf("UpsertEdge error = %v", err)
	}
	_ = repoDir

	if _, err := mgr.Fork(ctx, "intent-kind-test", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-kind-test", calcTax.ID, `func CalculateTax(v float64) float64 {
	return v * 0.15
}`); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	tests, err := sandbox.FindAffectedTests(ctx, mgr, "intent-kind-test")
	if err != nil {
		t.Fatalf("FindAffectedTests error = %v", err)
	}
	if len(tests) != 1 || tests[0].Name != "should_calculate_tax" {
		t.Fatalf("expected [should_calculate_tax], got %+v", tests)
	}
}

func TestVerifyNamespace_ConfigJSON(t *testing.T) {
	ctx := context.Background()
	testSrc := `package billing

import "testing"

func TestCalculateTax(t *testing.T) {
	if CalculateTax(100) != 20 {
		t.Fatalf("expected 20, got %v", CalculateTax(100))
	}
}
`
	repoDir, _, mgr, calcTax := setupTestRepo(t, testSrc)

	svcsDir := filepath.Join(repoDir, ".svcs")
	if err := os.MkdirAll(svcsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll .svcs error = %v", err)
	}
	cfgJSON := `{"go_test_cmd":"go test -v ./...","python_test_cmd":"pytest","verification_timeout_seconds":25}`
	if err := os.WriteFile(filepath.Join(svcsDir, "config.json"), []byte(cfgJSON), 0o644); err != nil {
		t.Fatalf("write config.json error = %v", err)
	}

	if _, err := mgr.Fork(ctx, "intent-cfg", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-cfg", calcTax.ID, `func CalculateTax(v float64) float64 {
	return v * 0.2
}`); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	proof, err := sandbox.VerifyNamespace(ctx, mgr, "intent-cfg", sandbox.VerifyOptions{
		SourceDir:   repoDir,
		TempBaseDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("VerifyNamespace error = %v (output:\n%s)", err, proof.Output)
	}
	if proof.Command != "go test -v ./..." {
		t.Fatalf("expected configured command %q, got %q", "go test -v ./...", proof.Command)
	}
}

func TestVerifyNamespace_PolyglotDispatchNotRoutedToGo(t *testing.T) {
	ctx := context.Background()
	repoDir, st, mgr, calcTax := setupTestRepo(t, `package billing`)

	rustTest, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:        "it_computes_tax",
		Kind:        "test",
		Language:    "rust",
		FilePath:    "src/lib.rs",
		Signature:   "fn it_computes_tax()",
		ContentHash: "hash_rust_test",
		Body:        "#[test] fn it_computes_tax() {}",
	})
	if err != nil {
		t.Fatalf("UpsertSymbol error = %v", err)
	}
	if err := st.AddEdge(ctx, store.Edge{
		FromID: rustTest.ID,
		ToID:   calcTax.ID,
		Kind:   store.EdgeVerifies,
	}); err != nil {
		t.Fatalf("UpsertEdge error = %v", err)
	}

	if _, err := mgr.Fork(ctx, "intent-rust", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-rust", calcTax.ID, `func CalculateTax(v float64) float64 {
	return v * 0.3
}`); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	proof, _ := sandbox.VerifyNamespace(ctx, mgr, "intent-rust", sandbox.VerifyOptions{
		SourceDir:   repoDir,
		TempBaseDir: t.TempDir(),
	})
	if !strings.HasPrefix(proof.Command, "cargo test") {
		t.Fatalf("expected cargo test dispatch for rust test, got %q", proof.Command)
	}
}

func TestMaterializeWorkspace_AppliesSymbolDeletions(t *testing.T) {
	ctx := context.Background()
	testSrc := `package billing

import "testing"

func TestCalculateTax(t *testing.T) {
	if CalculateTax(100) != 10 {
		t.Fatalf("unexpected tax")
	}
}
`
	repoDir, _, mgr, calcTax := setupTestRepo(t, testSrc)

	if _, err := mgr.Fork(ctx, "intent-del", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if err := mgr.DeleteSymbol(ctx, "intent-del", calcTax.ID); err != nil {
		t.Fatalf("DeleteSymbol error = %v", err)
	}

	ws, err := sandbox.MaterializeWorkspace(ctx, mgr, "intent-del", sandbox.MaterializeOptions{
		SourceDir:   repoDir,
		TempBaseDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("MaterializeWorkspace error = %v", err)
	}
	t.Cleanup(func() { _ = ws.Cleanup() })

	renderedBytes, err := os.ReadFile(filepath.Join(ws.RootDir, "billing.go"))
	if err != nil {
		t.Fatalf("read materialized billing.go error = %v", err)
	}
	rendered := string(renderedBytes)
	if strings.Contains(rendered, "CalculateTax") {
		t.Fatalf("expected deleted symbol CalculateTax removed from workspace, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Unrelated") {
		t.Fatalf("expected sibling symbol Unrelated preserved in workspace, got:\n%s", rendered)
	}
}

func TestVerifyNamespace_ZeroTestsCompilesAndCatchesError(t *testing.T) {
	ctx := context.Background()
	repoDir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte("module example.com/notests\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("write go.mod error = %v", err)
	}
	src := "package notests\n\nfunc Helper() int {\n\treturn 1\n}\n"
	if err := os.WriteFile(filepath.Join(repoDir, "helper.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write helper.go error = %v", err)
	}

	dbDir := t.TempDir()
	st, err := store.OpenSQLite(ctx, filepath.Join(dbDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	syms, err := graph.IndexFile(ctx, st, "helper.go", []byte(src))
	if err != nil || len(syms) == 0 {
		t.Fatalf("IndexFile error = %v", err)
	}
	mgr, err := namespace.OpenManager(ctx, filepath.Join(dbDir, "ns.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	if _, err := mgr.Fork(ctx, "intent-compile-err", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-compile-err", syms[0].ID, "func Helper() int {\n\treturn UndefinedSymbol()\n}"); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	proof, err := sandbox.VerifyNamespace(ctx, mgr, "intent-compile-err", sandbox.VerifyOptions{
		SourceDir:   repoDir,
		TempBaseDir: t.TempDir(),
	})
	if !errors.Is(err, sandbox.ErrVerificationFailed) {
		t.Fatalf("expected ErrVerificationFailed for compile error with 0 tests, got err=%v proof=%+v", err, proof)
	}
	if proof.ExitCode == 0 {
		t.Fatalf("expected non-zero exit code for compile failure, got %+v", proof)
	}
}
