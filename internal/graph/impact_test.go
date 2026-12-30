package graph_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func TestAnalyzeImpact_And_SearchGraph(t *testing.T) {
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

	codeSrc := `package billing

func ComputeRate(base float64) float64 {
	return base * 0.15
}

func InvoiceTotal(amount float64) float64 {
	return amount + ComputeRate(amount)
}
`
	testSrc := `package billing

import "testing"

func TestInvoiceTotal(t *testing.T) {
	if InvoiceTotal(100) <= 100 {
		t.Fatal("bad total")
	}
}
`
	syms, err := graph.IndexFile(ctx, st, "billing.go", []byte(codeSrc))
	if err != nil || len(syms) < 2 {
		t.Fatalf("IndexFile(billing.go) error = %v", err)
	}
	if _, err := graph.IndexFile(ctx, st, "billing_test.go", []byte(testSrc)); err != nil {
		t.Fatalf("IndexFile(billing_test.go) error = %v", err)
	}

	if err := st.SaveChangeSet(ctx, store.ChangeSet{
		ID:                "cs_tax_01",
		Intent:            "Implement progressive billing tax rate",
		SemanticDiff:      `{"intent_id":"i0","changes":[]}`,
		VerificationProof: `{"exit_code":0}`,
	}); err != nil {
		t.Fatalf("SaveChangeSet error = %v", err)
	}

	// FTS5 SearchGraph should find both ComputeRate symbol and cs_tax_01 changeset.
	searchRes, err := graph.Search(ctx, st, graph.SearchOptions{
		Query: "rate",
		Scope: "all",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("graph.Search error = %v", err)
	}
	if len(searchRes.Symbols) == 0 || len(searchRes.ChangeSets) == 0 {
		t.Fatalf("expected FTS5 hits in both symbols and changesets, got %+v", searchRes)
	}

	// Open two competing namespaces touching ComputeRate.
	var computeRate store.Symbol
	for _, s := range syms {
		if s.Name == "ComputeRate" {
			computeRate = s
			break
		}
	}
	if _, err := mgr.Fork(ctx, "ns-agent-1", ""); err != nil {
		t.Fatalf("Fork ns-agent-1 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-agent-1", computeRate.ID, "func ComputeRate(base float64) float64 {\n\treturn base * 0.2\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-agent-1 error = %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-agent-2", ""); err != nil {
		t.Fatalf("Fork ns-agent-2 error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-agent-2", computeRate.ID, "func ComputeRate(base float64) float64 {\n\treturn base * 0.25\n}"); err != nil {
		t.Fatalf("PatchSymbol ns-agent-2 error = %v", err)
	}

	report, err := graph.AnalyzeImpact(ctx, st, mgr, graph.ImpactOptions{
		Symbol: "ComputeRate",
	})
	if err != nil {
		t.Fatalf("AnalyzeImpact error = %v", err)
	}
	if len(report.DirectCallers) != 1 || report.DirectCallers[0].Name != "InvoiceTotal" {
		t.Fatalf("expected direct caller InvoiceTotal, got %+v", report.DirectCallers)
	}
	if len(report.AffectedTests) != 1 || report.AffectedTests[0].Name != "TestInvoiceTotal" {
		t.Fatalf("expected affected test TestInvoiceTotal, got %+v", report.AffectedTests)
	}
	if len(report.CompetingNamespaces) < 2 {
		t.Fatalf("expected >=2 competing namespaces, got %+v", report.CompetingNamespaces)
	}
}
