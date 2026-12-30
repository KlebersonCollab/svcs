package graph_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func openNamespaceManager(t *testing.T, st store.Store) *namespace.Manager {
	t.Helper()
	mgr, err := namespace.OpenManager(context.Background(), filepath.Join(t.TempDir(), "ns.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr
}

func TestComputeSemanticDiff(t *testing.T) {
	ctx := context.Background()
	st := openGraphStore(t)

	src := []byte(`package billing

func CalculateTax(v float64) float64 {
	return v * 0.1
}
`)
	syms, err := graph.IndexFile(ctx, st, "billing.go", src)
	if err != nil {
		t.Fatalf("IndexFile error = %v", err)
	}
	if len(syms) != 1 {
		t.Fatalf("expected 1 symbol, got %d", len(syms))
	}
	calcTax := syms[0]

	mgr := openNamespaceManager(t, st)
	if _, err := mgr.Fork(ctx, "intent-diff", "cs_base"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}

	_, err = mgr.PatchSymbol(ctx, "intent-diff", calcTax.ID, `func CalculateTax(v float64, rate float64) float64 {
	return v * rate
}`)
	if err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	addedSym, err := mgr.AddSymbol(ctx, "intent-diff", "billing.go", `func ApplyDiscount(v float64) float64 {
	return v * 0.9
}`)
	if err != nil {
		t.Fatalf("AddSymbol error = %v", err)
	}

	diff, err := graph.ComputeSemanticDiff(ctx, mgr, "intent-diff")
	if err != nil {
		t.Fatalf("ComputeSemanticDiff error = %v", err)
	}
	if len(diff.Changes) != 2 {
		t.Fatalf("expected 2 symbol diffs, got %d", len(diff.Changes))
	}

	byID := make(map[string]graph.SymbolDiff, len(diff.Changes))
	for _, c := range diff.Changes {
		byID[c.SymbolID] = c
	}

	mod, ok := byID[calcTax.ID]
	if !ok {
		t.Fatalf("missing diff for %s", calcTax.ID)
	}
	if mod.ChangeType != "modified" {
		t.Fatalf("expected ChangeType=modified, got %q", mod.ChangeType)
	}
	if !mod.SignatureChanged {
		t.Fatalf("expected SignatureChanged=true for CalculateTax")
	}
	if mod.BeforeSignature == mod.AfterSignature {
		t.Fatalf("expected BeforeSignature != AfterSignature, both %q", mod.BeforeSignature)
	}
	if mod.BeforeContentHash == mod.AfterContentHash {
		t.Fatalf("expected content hash change")
	}

	add, ok := byID[addedSym.ID]
	if !ok {
		t.Fatalf("missing diff for added symbol %s", addedSym.ID)
	}
	if add.ChangeType != "added" {
		t.Fatalf("expected ChangeType=added, got %q", add.ChangeType)
	}
	if add.AfterSignature == "" {
		t.Fatalf("expected non-empty AfterSignature for added symbol")
	}
}

func TestBuildChangeSet_MissingIntentRejected(t *testing.T) {
	ctx := context.Background()
	st := openGraphStore(t)

	syms, err := graph.IndexFile(ctx, st, "billing.go", []byte(`package billing

func CalculateTax(v float64) float64 {
	return v * 0.1
}
`))
	if err != nil {
		t.Fatalf("IndexFile error = %v", err)
	}

	mgr := openNamespaceManager(t, st)
	if _, err := mgr.Fork(ctx, "intent-ac2", "cs_0"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "intent-ac2", syms[0].ID, `func CalculateTax(v float64) float64 {
	return v * 0.2
}`); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	for _, badIntent := range []string{"", "   \t\n  "} {
		_, err := graph.BuildChangeSet(ctx, mgr, "intent-ac2", graph.ChangeSetOptions{
			ParentID:          "cs_0",
			Intent:            badIntent,
			VerificationProof: `{"exit_code":0,"output_sha256":"abc123"}`,
		})
		if !errors.Is(err, graph.ErrMissingIntent) {
			t.Fatalf("expected ErrMissingIntent for %q, got %v", badIntent, err)
		}
	}

	_, err = graph.BuildChangeSet(ctx, mgr, "intent-ac2", graph.ChangeSetOptions{
		ParentID: "cs_0",
		Intent:   "AC-1: increase tax rate to 20%",
	})
	if !errors.Is(err, graph.ErrMissingVerificationProof) {
		t.Fatalf("expected ErrMissingVerificationProof when proof is empty, got %v", err)
	}

	for _, badProof := range []string{
		"not-json",
		`{"output_sha256":"abc123"}`,
		`{"exit_code":1,"output_sha256":"abc123"}`,
		"exit_code=1;sha256=abc123",
	} {
		_, err := graph.BuildChangeSet(ctx, mgr, "intent-ac2", graph.ChangeSetOptions{
			ParentID:          "cs_0",
			Intent:            "AC-1: increase tax rate to 20%",
			VerificationProof: badProof,
		})
		if !errors.Is(err, graph.ErrVerificationFailed) {
			t.Fatalf("expected ErrVerificationFailed for proof %q, got %v", badProof, err)
		}
	}

	if _, err := graph.BuildChangeSet(ctx, mgr, "intent-ac2", graph.ChangeSetOptions{
		ParentID:          "cs_0",
		Intent:            "AC-1: increase tax rate to 20%",
		VerificationProof: "exit_code=0;sha256=abc123",
	}); err != nil {
		t.Fatalf("BuildChangeSet key-value exit_code=0 error = %v", err)
	}

	cs, err := graph.BuildChangeSet(ctx, mgr, "intent-ac2", graph.ChangeSetOptions{
		ParentID:          "cs_0",
		Intent:            "AC-1: increase tax rate to 20%",
		VerificationProof: `{"exit_code":0,"output_sha256":"abc123"}`,
	})
	if err != nil {
		t.Fatalf("BuildChangeSet valid error = %v", err)
	}
	if cs.ID == "" || cs.Intent == "" || cs.SemanticDiff == "" || cs.VerificationProof == "" {
		t.Fatalf("expected all ChangeSet blocks populated, got %+v", cs)
	}
}

func TestHistoryWhyLineage(t *testing.T) {
	ctx := context.Background()
	st := openGraphStore(t)

	syms, err := graph.IndexFile(ctx, st, "billing.go", []byte(`package billing

func CalculateTax(v float64) float64 {
	return v * 0.1
}

func Unrelated() int {
	return 1
}
`))
	if err != nil {
		t.Fatalf("IndexFile error = %v", err)
	}
	var calcTax, unrelated store.Symbol
	for _, s := range syms {
		switch s.Name {
		case "CalculateTax":
			calcTax = s
		case "Unrelated":
			unrelated = s
		}
	}

	mgr := openNamespaceManager(t, st)

	// cs1 touches CalculateTax.
	if _, err := mgr.Fork(ctx, "ns-1", ""); err != nil {
		t.Fatalf("Fork ns-1 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-1", calcTax.ID, `func CalculateTax(v float64) float64 {
	return v * 0.15
}`); err != nil {
		t.Fatalf("PatchSymbol ns-1 error = %v", err)
	}
	cs1, err := graph.CommitChangeSet(ctx, mgr, "ns-1", graph.ChangeSetOptions{
		Intent:            "AC-1: raise tax to 15%",
		VerificationProof: `{"exit_code":0,"output_sha256":"proof1"}`,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs1 error = %v", err)
	}
	if _, err := mgr.Get(ctx, "ns-1"); !errors.Is(err, namespace.ErrNamespaceNotFound) {
		t.Fatalf("expected committed namespace ns-1 to be discarded, got err=%v", err)
	}

	// cs2 touches only Unrelated.
	if _, err := mgr.Fork(ctx, "ns-2", cs1.ID); err != nil {
		t.Fatalf("Fork ns-2 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-2", unrelated.ID, `func Unrelated() int {
	return 2
}`); err != nil {
		t.Fatalf("PatchSymbol ns-2 error = %v", err)
	}
	cs2, err := graph.CommitChangeSet(ctx, mgr, "ns-2", graph.ChangeSetOptions{
		ParentID:          cs1.ID,
		Intent:            "AC-2: bump unrelated constant",
		VerificationProof: `{"exit_code":0,"output_sha256":"proof2"}`,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs2 error = %v", err)
	}

	// cs3 touches CalculateTax again.
	if _, err := mgr.Fork(ctx, "ns-3", cs2.ID); err != nil {
		t.Fatalf("Fork ns-3 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-3", calcTax.ID, `func CalculateTax(v float64) float64 {
	if v > 1000 {
		return 200
	}
	return v * 0.15
}`); err != nil {
		t.Fatalf("PatchSymbol ns-3 error = %v", err)
	}
	cs3, err := graph.CommitChangeSet(ctx, mgr, "ns-3", graph.ChangeSetOptions{
		ParentID:          cs2.ID,
		Intent:            "AC-3: cap tax at 200",
		VerificationProof: `{"exit_code":0,"output_sha256":"proof3"}`,
	})
	if err != nil {
		t.Fatalf("CommitChangeSet cs3 error = %v", err)
	}

	entries, err := graph.Why(ctx, st, cs3.ID, calcTax.ID)
	if err != nil {
		t.Fatalf("Why error = %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 lineage entries for CalculateTax, got %d: %+v", len(entries), entries)
	}
	if entries[0].ChangeSetID != cs3.ID || entries[0].Intent != "AC-3: cap tax at 200" {
		t.Fatalf("unexpected newest entry: %+v", entries[0])
	}
	if entries[1].ChangeSetID != cs1.ID || entries[1].Intent != "AC-1: raise tax to 15%" {
		t.Fatalf("unexpected oldest entry: %+v", entries[1])
	}

	emptyEntries, err := graph.Why(ctx, st, cs3.ID, "sym_nonexistent")
	if err != nil {
		t.Fatalf("Why nonexistent error = %v", err)
	}
	if len(emptyEntries) != 0 {
		t.Fatalf("expected 0 entries for nonexistent symbol, got %d", len(emptyEntries))
	}
}
