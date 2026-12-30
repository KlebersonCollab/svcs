package namespace_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

func setupTestEnv(t *testing.T) (context.Context, *store.SQLiteStore, *namespace.Manager) {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "svcs.db")

	st, err := store.OpenSQLite(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	mgr, err := namespace.OpenManager(ctx, dbPath, st)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	return ctx, st, mgr
}

func seedGoService(t *testing.T, ctx context.Context, st store.Store) (validateSym, formatSym store.Symbol) {
	t.Helper()
	src := []byte(`package service

func ValidateOrder(id string) error {
	if id == "" {
		return nil
	}
	return nil
}

func FormatInvoice(id string) string {
	return "INV-" + id
}
`)
	syms, err := graph.IndexFile(ctx, st, "service.go", src)
	if err != nil {
		t.Fatalf("IndexFile: %v", err)
	}
	for _, s := range syms {
		switch s.Name {
		case "ValidateOrder":
			validateSym = s
		case "FormatInvoice":
			formatSym = s
		}
	}
	if validateSym.ID == "" || formatSym.ID == "" {
		t.Fatalf("expected both ValidateOrder and FormatInvoice to be indexed")
	}
	return validateSym, formatSym
}

func TestNamespaceForkListDiscardAndValidation(t *testing.T) {
	ctx, st, mgr := setupTestEnv(t)
	validateSym, _ := seedGoService(t, ctx, st)

	// Invalid intent IDs must be rejected.
	for _, badID := range []string{"", "invalid/slash", "has space"} {
		if _, err := mgr.Fork(ctx, badID, "cs_base"); !errors.Is(err, namespace.ErrInvalidIntentID) {
			t.Fatalf("Fork(%q) error = %v, want ErrInvalidIntentID", badID, err)
		}
	}

	// Valid fork creates CoW pointer with empty overlay.
	ns, err := mgr.Fork(ctx, "feat-auth-01", "cs_base")
	if err != nil {
		t.Fatalf("Fork: %v", err)
	}
	if ns.IntentID != "feat-auth-01" || ns.BaseChangeSetID != "cs_base" {
		t.Fatalf("unexpected namespace metadata: %+v", ns)
	}

	// Duplicate intent ID must be rejected.
	if _, err := mgr.Fork(ctx, "feat-auth-01", "cs_base"); !errors.Is(err, namespace.ErrNamespaceExists) {
		t.Fatalf("duplicate Fork error = %v, want ErrNamespaceExists", err)
	}

	// CoW read falls back to base store without duplicating symbols in overlay.
	overlaySyms, err := mgr.ListOverlaySymbols(ctx, "feat-auth-01")
	if err != nil {
		t.Fatalf("ListOverlaySymbols: %v", err)
	}
	if len(overlaySyms) != 0 {
		t.Fatalf("expected 0 overlay symbols right after fork, got %d", len(overlaySyms))
	}

	got, err := mgr.GetSymbol(ctx, "feat-auth-01", validateSym.ID)
	if err != nil {
		t.Fatalf("GetSymbol CoW fallback: %v", err)
	}
	if got.Name != "ValidateOrder" {
		t.Fatalf("GetSymbol.Name = %q, want ValidateOrder", got.Name)
	}

	// List and Discard.
	list, err := mgr.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].IntentID != "feat-auth-01" {
		t.Fatalf("unexpected List result: %+v", list)
	}

	if err := mgr.Discard(ctx, "feat-auth-01"); err != nil {
		t.Fatalf("Discard: %v", err)
	}
	if _, err := mgr.Get(ctx, "feat-auth-01"); !errors.Is(err, namespace.ErrNamespaceNotFound) {
		t.Fatalf("Get after Discard = %v, want ErrNamespaceNotFound", err)
	}
}

func TestNamespaceOverlayIsolation(t *testing.T) {
	ctx, st, mgr := setupTestEnv(t)
	validateSym, _ := seedGoService(t, ctx, st)

	if _, err := mgr.Fork(ctx, "agent-a-fix", "cs_base"); err != nil {
		t.Fatalf("Fork A: %v", err)
	}
	if _, err := mgr.Fork(ctx, "agent-b-fix", "cs_base"); err != nil {
		t.Fatalf("Fork B: %v", err)
	}

	newBody := `func ValidateOrder(id string) error {
	if len(id) < 3 {
		return nil
	}
	return nil
}`
	patched, err := mgr.PatchSymbol(ctx, "agent-a-fix", validateSym.ID, newBody)
	if err != nil {
		t.Fatalf("PatchSymbol: %v", err)
	}
	if patched.ContentHash == validateSym.ContentHash {
		t.Fatalf("expected patched ContentHash to change")
	}

	// Namespace A sees patched symbol.
	gotA, err := mgr.GetSymbol(ctx, "agent-a-fix", validateSym.ID)
	if err != nil {
		t.Fatalf("GetSymbol A: %v", err)
	}
	if gotA.ContentHash != patched.ContentHash {
		t.Fatalf("Namespace A did not see patched symbol")
	}

	// Namespace B and base store still see original symbol.
	gotB, err := mgr.GetSymbol(ctx, "agent-b-fix", validateSym.ID)
	if err != nil {
		t.Fatalf("GetSymbol B: %v", err)
	}
	if gotB.ContentHash != validateSym.ContentHash {
		t.Fatalf("Namespace B was polluted by Namespace A patch")
	}

	gotBase, err := st.GetSymbol(ctx, validateSym.ID)
	if err != nil {
		t.Fatalf("base GetSymbol: %v", err)
	}
	if gotBase.ContentHash != validateSym.ContentHash {
		t.Fatalf("base store was modified by Namespace A patch")
	}
}

func TestPatchSymbolSyntaxValidationGate(t *testing.T) {
	ctx, st, mgr := setupTestEnv(t)
	validateSym, _ := seedGoService(t, ctx, st)

	if _, err := mgr.Fork(ctx, "ns_1", "cs_base"); err != nil {
		t.Fatalf("Fork: %v", err)
	}

	// AC-2: Invalid Go syntax (missing closing brace) must be rejected immediately.
	invalidGo := `func ValidateOrder(id string) error {
	if id == "" {
		return nil
`
	if _, err := mgr.PatchSymbol(ctx, "ns_1", validateSym.ID, invalidGo); !errors.Is(err, parser.ErrSyntaxParse) {
		t.Fatalf("PatchSymbol invalid Go error = %v, want ErrSyntaxParse", err)
	}

	// Namespace must remain unmodified.
	overlaySyms, err := mgr.ListOverlaySymbols(ctx, "ns_1")
	if err != nil {
		t.Fatalf("ListOverlaySymbols: %v", err)
	}
	if len(overlaySyms) != 0 {
		t.Fatalf("expected 0 overlay symbols after rejected patch, got %d", len(overlaySyms))
	}

	// Non-existent symbol ID must return ErrNotFound.
	if _, err := mgr.PatchSymbol(ctx, "ns_1", "non_existent_sym", `func Foo() {}`); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("PatchSymbol missing symbol = %v, want ErrNotFound", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns_1", "", `func Foo() {}`); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("PatchSymbol empty symbol = %v, want ErrNotFound", err)
	}

	// Python symbol syntax validation.
	pySyms, err := graph.IndexFile(ctx, st, "billing.py", []byte("def calc_tax(amount):\n    return amount * 0.1\n"))
	if err != nil {
		t.Fatalf("IndexFile python: %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns_1", pySyms[0].ID, "def calc_tax(amount:\n    return 0\n"); !errors.Is(err, parser.ErrSyntaxParse) {
		t.Fatalf("PatchSymbol invalid Python error = %v, want ErrSyntaxParse", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns_1", pySyms[0].ID, "def calc_tax(amount):\n    return amount * 0.2\n"); err != nil {
		t.Fatalf("PatchSymbol valid Python error = %v", err)
	}
}
