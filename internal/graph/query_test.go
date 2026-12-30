package graph_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/store"
)

func openGraphStore(t *testing.T) store.Store {
	t.Helper()
	st, err := store.OpenSQLite(context.Background(), filepath.Join(t.TempDir(), "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestIndexAndQuerySubgraph(t *testing.T) {
	ctx := context.Background()
	st := openGraphStore(t)

	goSrc := []byte(`package billing

func CalculateTax(v float64) float64 {
	return v * 0.1
}

func Checkout(v float64) float64 {
	return CalculateTax(v)
}

func Unrelated() int {
	return 42
}
`)
	pyTestSrc := []byte(`def test_calculate_tax():
    assert CalculateTax(100) == 10
`)

	if _, err := graph.IndexFile(ctx, st, "billing.go", goSrc); err != nil {
		t.Fatalf("IndexFile(billing.go) error = %v", err)
	}
	if _, err := graph.IndexFile(ctx, st, "test_billing.py", pyTestSrc); err != nil {
		t.Fatalf("IndexFile(test_billing.py) error = %v", err)
	}

	sub, err := graph.Query(ctx, st, "CalculateTax", 2)
	if err != nil {
		t.Fatalf("Query(CalculateTax, 2) error = %v", err)
	}

	names := make(map[string]bool)
	for _, s := range sub.Symbols {
		names[s.Name] = true
	}
	for _, want := range []string{"CalculateTax", "Checkout", "test_calculate_tax"} {
		if !names[want] {
			t.Fatalf("expected %q in subgraph, got %v", want, names)
		}
	}
	if names["Unrelated"] {
		t.Fatalf("Unrelated should not be in CalculateTax subgraph")
	}
}

func TestQueryBoundaryChecks(t *testing.T) {
	ctx := context.Background()
	st := openGraphStore(t)

	if _, err := graph.Query(ctx, st, "CalculateTax", -1); !errors.Is(err, graph.ErrInvalidDepth) {
		t.Fatalf("expected ErrInvalidDepth for -1, got %v", err)
	}
	if _, err := graph.Query(ctx, st, "CalculateTax", 100); !errors.Is(err, graph.ErrInvalidDepth) {
		t.Fatalf("expected ErrInvalidDepth for 100, got %v", err)
	}
	if _, err := graph.Query(ctx, st, "MissingSymbol", 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing symbol, got %v", err)
	}
}

func TestResolveHomonymousEdgePrefersSameDirectory(t *testing.T) {
	ctx := context.Background()
	st := openGraphStore(t)

	if _, err := graph.IndexFile(ctx, st, "alpha/helper.go", []byte("package alpha\n\nfunc Helper() int { return 1 }\n")); err != nil {
		t.Fatalf("IndexFile alpha/helper.go: %v", err)
	}
	bSyms, err := graph.IndexFile(ctx, st, "beta/helper.go", []byte("package beta\n\nfunc Helper() int { return 2 }\n"))
	if err != nil {
		t.Fatalf("IndexFile beta/helper.go: %v", err)
	}
	callerSyms, err := graph.IndexFile(ctx, st, "beta/caller.go", []byte("package beta\n\nfunc RunBeta() int { return Helper() }\n"))
	if err != nil {
		t.Fatalf("IndexFile beta/caller.go: %v", err)
	}

	edges, err := st.GetEdgesFrom(ctx, callerSyms[0].ID)
	if err != nil || len(edges) != 1 {
		t.Fatalf("expected 1 outgoing edge from RunBeta, got %+v (err=%v)", edges, err)
	}
	if edges[0].ToID != bSyms[0].ID {
		t.Fatalf("expected RunBeta in beta/ to resolve Helper to beta/helper.go (%s), got %s", bSyms[0].ID, edges[0].ToID)
	}
}

func TestQueryWithOptions_ViewsDirectionAndTokenBudget(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenSQLite(ctx, filepath.Join(t.TempDir(), "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	src := `package app

func Leaf() string {
	return "leaf-body-content-0123456789"
}

func Mid() string {
	return Leaf() + "-mid-body-content-0123456789"
}

func Entry() string {
	return Mid() + "-entry-body-content-0123456789"
}
`
	if _, err := graph.IndexFile(ctx, st, "app.go", []byte(src)); err != nil {
		t.Fatalf("IndexFile error = %v", err)
	}

	// 1. Skeleton view strips all bodies.
	skel, err := graph.QueryWithOptions(ctx, st, "Mid", graph.QueryOptions{
		Depth: 1,
		View:  "skeleton",
	})
	if err != nil {
		t.Fatalf("QueryWithOptions(skeleton) error = %v", err)
	}
	if len(skel.Symbols) != 3 {
		t.Fatalf("expected 3 symbols in skeleton, got %d", len(skel.Symbols))
	}
	for _, s := range skel.Symbols {
		if s.Body != "" {
			t.Fatalf("expected empty Body in skeleton view for %s, got %q", s.Name, s.Body)
		}
	}

	// 2. Hybrid view keeps root body and strips neighbor bodies.
	hyb, err := graph.QueryWithOptions(ctx, st, "Mid", graph.QueryOptions{
		Depth: 1,
		View:  "hybrid",
	})
	if err != nil {
		t.Fatalf("QueryWithOptions(hybrid) error = %v", err)
	}
	for _, s := range hyb.Symbols {
		if s.Name == "Mid" && s.Body == "" {
			t.Fatalf("expected root Mid to retain Body in hybrid view")
		}
		if s.Name != "Mid" && s.Body != "" {
			t.Fatalf("expected neighbor %s to have empty Body in hybrid view", s.Name)
		}
	}

	// 3. Outgoing direction from Mid only reaches Leaf, not Entry.
	outSub, err := graph.QueryWithOptions(ctx, st, "Mid", graph.QueryOptions{
		Depth:     1,
		Direction: "outgoing",
		View:      "skeleton",
	})
	if err != nil {
		t.Fatalf("QueryWithOptions(outgoing) error = %v", err)
	}
	for _, s := range outSub.Symbols {
		if s.Name == "Entry" {
			t.Fatalf("outgoing query from Mid should not include caller Entry")
		}
	}

	// 4. Tight MaxTokens truncates neighbors and sets metadata.
	budgetSub, err := graph.QueryWithOptions(ctx, st, "Mid", graph.QueryOptions{
		Depth:     1,
		View:      "full",
		MaxTokens: 35,
	})
	if err != nil {
		t.Fatalf("QueryWithOptions(MaxTokens) error = %v", err)
	}
	if !budgetSub.Truncated || budgetSub.OmittedSymbols == 0 {
		t.Fatalf("expected Truncated=true and OmittedSymbols>0, got %+v", budgetSub)
	}
}
