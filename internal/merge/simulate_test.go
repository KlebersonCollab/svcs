package merge_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/merge"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func setupMergeEnv(t *testing.T) (context.Context, *store.SQLiteStore, *namespace.Manager) {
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

func seedServiceFile(t *testing.T, ctx context.Context, st store.Store) (validateSym, formatSym store.Symbol) {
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
	return validateSym, formatSym
}

func TestSimulateDisjointSameFileMerge(t *testing.T) {
	ctx, st, mgr := setupMergeEnv(t)
	validateSym, formatSym := seedServiceFile(t, ctx, st)

	if _, err := mgr.Fork(ctx, "ns-a", "cs_base"); err != nil {
		t.Fatalf("Fork A: %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-b", "cs_base"); err != nil {
		t.Fatalf("Fork B: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-a", validateSym.ID, `func ValidateOrder(id string) error {
	if len(id) == 0 {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol A: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-b", formatSym.ID, `func FormatInvoice(id string) string {
	return "INVOICE-" + id
}`); err != nil {
		t.Fatalf("PatchSymbol B: %v", err)
	}

	res, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b")
	if err != nil {
		t.Fatalf("Simulate: %v", err)
	}
	if res.Conflict {
		t.Fatalf("expected Conflict=false, got true (collisions=%+v, contracts=%+v)", res.SymbolCollisions, res.ContractConflicts)
	}
	if len(res.CombinedSymbols) != 2 {
		t.Fatalf("expected 2 combined symbols, got %d", len(res.CombinedSymbols))
	}
}

func TestSimulateSameSymbolCollision(t *testing.T) {
	ctx, st, mgr := setupMergeEnv(t)
	validateSym, _ := seedServiceFile(t, ctx, st)

	if _, err := mgr.Fork(ctx, "ns-a", "cs_base"); err != nil {
		t.Fatalf("Fork A: %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-b", "cs_base"); err != nil {
		t.Fatalf("Fork B: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-a", validateSym.ID, `func ValidateOrder(id string) error {
	if id == "bad" {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol A: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-b", validateSym.ID, `func ValidateOrder(id string) error {
	if id == "invalid" {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol B: %v", err)
	}

	res, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b")
	if !errors.Is(err, merge.ErrSymbolCollision) {
		t.Fatalf("Simulate error = %v, want ErrSymbolCollision", err)
	}
	if !res.Conflict || len(res.SymbolCollisions) != 1 {
		t.Fatalf("expected 1 symbol collision, got res=%+v", res)
	}
}

func TestSimulateContractConflictDetection(t *testing.T) {
	ctx, st, mgr := setupMergeEnv(t)
	validateSym, _ := seedServiceFile(t, ctx, st)

	if _, err := mgr.Fork(ctx, "ns-a", "cs_base"); err != nil {
		t.Fatalf("Fork A: %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-b", "cs_base"); err != nil {
		t.Fatalf("Fork B: %v", err)
	}

	// Namespace A changes ValidateOrder signature from 1 param to 2 params.
	if _, err := mgr.PatchSymbol(ctx, "ns-a", validateSym.ID, `func ValidateOrder(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol A: %v", err)
	}

	// Namespace B adds a new caller Checkout() calling ValidateOrder("123") with the old 1-arg signature.
	if _, err := mgr.AddSymbol(ctx, "ns-b", "checkout.go", `func Checkout() error {
	return ValidateOrder("123")
}`); err != nil {
		t.Fatalf("AddSymbol B: %v", err)
	}

	res, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b")
	if !errors.Is(err, merge.ErrContractConflict) {
		t.Fatalf("Simulate error = %v, want ErrContractConflict", err)
	}
	if !res.Conflict || len(res.ContractConflicts) == 0 {
		t.Fatalf("expected ContractConflicts, got %+v", res)
	}
	cc := res.ContractConflicts[0]
	if cc.CallerName != "Checkout" || cc.CalleeName != "ValidateOrder" {
		t.Fatalf("unexpected ContractConflict details: %+v", cc)
	}

	// If Namespace B updates Checkout() to pass 2 args matching the new signature, merge succeeds.
	if _, err := mgr.Fork(ctx, "ns-b-fixed", "cs_base"); err != nil {
		t.Fatalf("Fork B-fixed: %v", err)
	}
	if _, err := mgr.AddSymbol(ctx, "ns-b-fixed", "checkout.go", `func Checkout(ctx context.Context) error {
	return ValidateOrder(ctx, "123")
}`); err != nil {
		t.Fatalf("AddSymbol B-fixed: %v", err)
	}

	resOK, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b-fixed")
	if err != nil {
		t.Fatalf("Simulate fixed: %v", err)
	}
	if resOK.Conflict {
		t.Fatalf("expected Conflict=false when caller matches new signature, got %+v", resOK)
	}
}
