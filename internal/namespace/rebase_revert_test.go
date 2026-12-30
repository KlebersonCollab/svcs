package namespace_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func TestRebaseBaseDriftAndSymbolRevert(t *testing.T) {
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

	src := `package ops

func Alpha() int {
	return 1
}

func Beta() int {
	return 2
}
`
	syms, err := graph.IndexFile(ctx, st, "ops.go", []byte(src))
	if err != nil || len(syms) != 2 {
		t.Fatalf("IndexFile error = %v", err)
	}
	alpha, beta := syms[0], syms[1]

	// Commit Alpha v2 to establish snapshot history cs1.
	if _, err := mgr.Fork(ctx, "ns-v1", ""); err != nil {
		t.Fatalf("Fork ns-v1 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-v1", alpha.ID, "func Alpha() int {\n\treturn 10\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-v1 error = %v", err)
	}
	cs1, err := graph.CommitChangeSet(ctx, mgr, "ns-v1", graph.ChangeSetOptions{
		Intent:          "Alpha v2",
		AllowUnverified: true,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs1 error = %v", err)
	}

	// Fork ns-stale touching Alpha, while base advances Alpha to v3.
	if _, err := mgr.Fork(ctx, "ns-stale", cs1.ID); err != nil {
		t.Fatalf("Fork ns-stale error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-stale", alpha.ID, "func Alpha() int {\n\treturn 99\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-stale error = %v", err)
	}

	if _, err := mgr.Fork(ctx, "ns-v3", cs1.ID); err != nil {
		t.Fatalf("Fork ns-v3 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-v3", alpha.ID, "func Alpha() int {\n\treturn 30\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-v3 error = %v", err)
	}
	cs2, err := graph.CommitChangeSet(ctx, mgr, "ns-v3", graph.ChangeSetOptions{
		Intent:          "Alpha v3",
		AllowUnverified: true,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs2 error = %v", err)
	}

	// Base-drift check blocks committing ns-stale.
	_, err = graph.CommitChangeSet(ctx, mgr, "ns-stale", graph.ChangeSetOptions{
		Intent:          "Stale commit",
		AllowUnverified: true,
		CheckBaseDrift:  true,
	})
	if !errors.Is(err, graph.ErrBaseDrift) {
		t.Fatalf("expected ErrBaseDrift, got %v", err)
	}

	// Rebase on ns-stale reports conflict on Alpha.
	rebConflict, err := mgr.Rebase(ctx, "ns-stale", cs2.ID)
	if err != nil {
		t.Fatalf("Rebase error = %v", err)
	}
	if rebConflict.Rebased || len(rebConflict.Conflicts) != 1 {
		t.Fatalf("expected rebase conflict on Alpha, got %+v", rebConflict)
	}

	// Clean rebase when base advanced on Beta, not Alpha.
	if _, err := mgr.Fork(ctx, "ns-clean", cs2.ID); err != nil {
		t.Fatalf("Fork ns-clean error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-clean", alpha.ID, "func Alpha() int {\n\treturn 31\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-clean error = %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-beta", cs2.ID); err != nil {
		t.Fatalf("Fork ns-beta error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-beta", beta.ID, "func Beta() int {\n\treturn 20\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-beta error = %v", err)
	}
	cs3, err := graph.CommitChangeSet(ctx, mgr, "ns-beta", graph.ChangeSetOptions{
		Intent:          "Beta v2",
		AllowUnverified: true,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs3 error = %v", err)
	}

	rebClean, err := mgr.Rebase(ctx, "ns-clean", cs3.ID)
	if err != nil {
		t.Fatalf("Rebase clean error = %v", err)
	}
	if !rebClean.Rebased || len(rebClean.Conflicts) != 0 {
		t.Fatalf("expected clean rebase, got %+v", rebClean)
	}

	// RevertSymbol restores Alpha to cs1 ("return 10") inside a fresh namespace.
	if _, err := mgr.Fork(ctx, "ns-rev", cs3.ID); err != nil {
		t.Fatalf("Fork ns-rev error = %v", err)
	}
	reverted, err := mgr.RevertSymbol(ctx, "ns-rev", alpha.ID, cs1.ID)
	if err != nil {
		t.Fatalf("RevertSymbol error = %v", err)
	}
	if !strings.Contains(reverted.Body, "return 10") {
		t.Fatalf("expected Alpha reverted to cs1 (return 10), got:\n%s", reverted.Body)
	}
}
