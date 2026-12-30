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

func TestMergeApply_DisjointAndConflict(t *testing.T) {
	ctx := context.Background()
	dbDir := t.TempDir()
	st, err := store.OpenSQLite(ctx, filepath.Join(dbDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	mgr, err := namespace.OpenManager(ctx, filepath.Join(dbDir, "ns.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	defer mgr.Close()

	src := `package mathops

func Add(a, b int) int {
	return a + b
}

func Sub(a, b int) int {
	return a - b
}
`
	syms, err := graph.IndexFile(ctx, st, "math.go", []byte(src))
	if err != nil || len(syms) != 2 {
		t.Fatalf("IndexFile error = %v, len=%d", err, len(syms))
	}
	addSym, subSym := syms[0], syms[1]

	if _, err := mgr.Fork(ctx, "ns-a", ""); err != nil {
		t.Fatalf("Fork ns-a error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-a", addSym.ID, "func Add(a, b int) int {\n\treturn a + b + 1\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-a error = %v", err)
	}

	if _, err := mgr.Fork(ctx, "ns-b", ""); err != nil {
		t.Fatalf("Fork ns-b error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-b", subSym.ID, "func Sub(a, b int) int {\n\treturn a - b - 1\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-b error = %v", err)
	}

	applied, err := merge.Apply(ctx, mgr, "ns-a", "ns-b", "ns-merged")
	if err != nil {
		t.Fatalf("merge.Apply error = %v", err)
	}
	if applied.TargetNamespace != "ns-merged" || len(applied.CombinedSymbols) != 2 {
		t.Fatalf("unexpected ApplyResult: %+v", applied)
	}

	mergedSyms, err := mgr.ListOverlaySymbols(ctx, "ns-merged")
	if err != nil || len(mergedSyms) != 2 {
		t.Fatalf("expected 2 overlay symbols in ns-merged, got %d (err=%v)", len(mergedSyms), err)
	}

	// Conflicting edit on Add should fail without creating target namespace.
	if _, err := mgr.Fork(ctx, "ns-conflict", ""); err != nil {
		t.Fatalf("Fork ns-conflict error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-conflict", addSym.ID, "func Add(a, b int) int {\n\treturn a + b + 99\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-conflict error = %v", err)
	}

	_, err = merge.Apply(ctx, mgr, "ns-a", "ns-conflict", "ns-should-not-exist")
	if !errors.Is(err, merge.ErrSymbolCollision) {
		t.Fatalf("expected ErrSymbolCollision, got %v", err)
	}
	if _, getErr := mgr.Get(ctx, "ns-should-not-exist"); !errors.Is(getErr, namespace.ErrNamespaceNotFound) {
		t.Fatalf("expected ns-should-not-exist not created, got %v", getErr)
	}
}
