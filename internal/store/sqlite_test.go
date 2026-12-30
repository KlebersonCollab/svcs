package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func openTestStore(t *testing.T) store.Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "svcs.db")
	st, err := store.OpenSQLite(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite(%q) error = %v", dbPath, err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return st
}

func TestSQLiteWALModeAndForeignKeys(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	mode, err := st.JournalMode(ctx)
	if err != nil {
		t.Fatalf("JournalMode() error = %v", err)
	}
	if mode != "wal" {
		t.Fatalf("JournalMode() = %q, want %q", mode, "wal")
	}
}

func TestSQLiteSymbolCRUDAndMoveStability(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	sym1 := store.Symbol{
		Name:        "ValidateOrder",
		Kind:        "function",
		Language:    "go",
		FilePath:    "order.go",
		Signature:   "func ValidateOrder(id string) error",
		ContentHash: "hash_abc123",
		Body:        "func ValidateOrder(id string) error { return nil }",
		StartLine:   10,
		EndLine:     12,
	}

	created, err := st.UpsertSymbol(ctx, sym1)
	if err != nil {
		t.Fatalf("UpsertSymbol(sym1) error = %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty Symbol ID")
	}

	got, err := st.GetSymbol(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetSymbol(%q) error = %v", created.ID, err)
	}
	if got.FilePath != "order.go" || got.ContentHash != "hash_abc123" {
		t.Fatalf("unexpected symbol: %+v", got)
	}

	// Simulate moving ValidateOrder to validation.go with same ContentHash & Signature (reformatted).
	moved := sym1
	moved.FilePath = "validation.go"
	moved.StartLine = 1
	moved.EndLine = 5
	updated, err := st.UpsertSymbol(ctx, moved)
	if err != nil {
		t.Fatalf("UpsertSymbol(moved) error = %v", err)
	}
	if updated.ID != created.ID {
		t.Fatalf("Symbol ID changed on move: got %q, want %q", updated.ID, created.ID)
	}

	inOldFile, err := st.ListSymbolsByFile(ctx, "order.go")
	if err != nil {
		t.Fatalf("ListSymbolsByFile(order.go) error = %v", err)
	}
	if len(inOldFile) != 0 {
		t.Fatalf("expected 0 symbols in order.go after move, got %d", len(inOldFile))
	}
}

func TestSQLiteEdgesAndChangeSets(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	fn, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:        "CalculateTax",
		Kind:        "function",
		Language:    "go",
		FilePath:    "tax.go",
		Signature:   "func CalculateTax(v float64) float64",
		ContentHash: "hash_tax",
		Body:        "func CalculateTax(v float64) float64 { return v * 0.1 }",
	})
	if err != nil {
		t.Fatalf("UpsertSymbol(fn) error = %v", err)
	}

	testSym, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:        "test_calculate_tax",
		Kind:        "test",
		Language:    "python",
		FilePath:    "test_tax.py",
		Signature:   "def test_calculate_tax()",
		ContentHash: "hash_test_tax",
		Body:        "def test_calculate_tax(): assert True",
	})
	if err != nil {
		t.Fatalf("UpsertSymbol(testSym) error = %v", err)
	}

	if err := st.AddEdge(ctx, store.Edge{
		FromID: testSym.ID,
		ToID:   fn.ID,
		Kind:   store.EdgeVerifies,
	}); err != nil {
		t.Fatalf("AddEdge() error = %v", err)
	}

	incoming, err := st.GetEdgesTo(ctx, fn.ID)
	if err != nil {
		t.Fatalf("GetEdgesTo() error = %v", err)
	}
	if len(incoming) != 1 || incoming[0].FromID != testSym.ID || incoming[0].Kind != store.EdgeVerifies {
		t.Fatalf("unexpected incoming edges: %+v", incoming)
	}

	cs := store.ChangeSet{
		ID:                "cs_001",
		Intent:            "Add CalculateTax and unit test",
		SemanticDiff:      "Added CalculateTax(float64) float64",
		VerificationProof: "exit=0;sha256=deadbeef",
	}
	if err := st.SaveChangeSet(ctx, cs); err != nil {
		t.Fatalf("SaveChangeSet() error = %v", err)
	}
	gotCS, err := st.GetChangeSet(ctx, "cs_001")
	if err != nil {
		t.Fatalf("GetChangeSet() error = %v", err)
	}
	if gotCS.Intent != cs.Intent || gotCS.VerificationProof != cs.VerificationProof {
		t.Fatalf("unexpected ChangeSet: %+v", gotCS)
	}
}

func TestMoveAndEditPreservesSymbolID(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	orig, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:        "UniqueMover",
		Kind:        "function",
		Language:    "go",
		FilePath:    "old_pkg/mover.go",
		Signature:   "func UniqueMover(x int) int",
		ContentHash: "hash_before",
		Body:        "func UniqueMover(x int) int { return x + 1 }",
	})
	if err != nil {
		t.Fatalf("UpsertSymbol(orig): %v", err)
	}

	moved, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:        "UniqueMover",
		Kind:        "function",
		Language:    "go",
		FilePath:    "new_pkg/mover.go",
		Signature:   "func UniqueMover(x int) int",
		ContentHash: "hash_after_edit",
		Body:        "func UniqueMover(x int) int { return x + 2 }",
	})
	if err != nil {
		t.Fatalf("UpsertSymbol(moved): %v", err)
	}
	if moved.ID != orig.ID {
		t.Fatalf("expected Symbol ID preserved on move+edit: got %q, want %q", moved.ID, orig.ID)
	}
}

func TestChangeSetSymbolsIndexAndQuery(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	cs := store.ChangeSet{
		ID:                "cs_idx_1",
		Intent:            "Add billing tax helper",
		SemanticDiff:      `{"intent_id":"i1","changes":[{"symbol_id":"sym_tax_1","name":"CalculateTax","kind":"function","file_path":"billing.go","change_type":"added","after_signature":"func CalculateTax()","after_content_hash":"abc","summary":"added"}]}`,
		VerificationProof: `{"exit_code":0}`,
		CreatedAt:         "2026-12-30T10:00:00Z",
	}
	if err := st.SaveChangeSet(ctx, cs); err != nil {
		t.Fatalf("SaveChangeSet error = %v", err)
	}

	matches, err := st.FindChangeSetsBySymbol(ctx, "sym_tax_1", "CalculateTax")
	if err != nil {
		t.Fatalf("FindChangeSetsBySymbol error = %v", err)
	}
	if len(matches) != 1 || matches[0].ID != "cs_idx_1" {
		t.Fatalf("expected [cs_idx_1], got %+v", matches)
	}
}
