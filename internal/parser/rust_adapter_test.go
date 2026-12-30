package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseRustSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`pub struct Order {
    pub amount: f64,
}

pub enum Currency {
    Usd,
    Eur,
}

pub trait Taxable {
    fn rate(&self) -> f64;
}

impl Order {
    pub fn new(amount: f64) -> Self {
        Self { amount }
    }

    pub fn total(&self) -> f64 {
        calculate_tax(self.amount)
    }
}

pub fn calculate_tax(amount: f64) -> f64 {
    amount * 0.1
}

pub fn checkout(order: &Order) -> f64 {
    let created = Order::new(order.amount);
    created.total()
}

mod tests {
    use super::*;

    #[test]
    fn it_verifies_tax() {
        let o = Order::new(100.0);
        let _ = o.total();
        let _ = calculate_tax(100.0);
    }

    fn test_prefix_fn() {
        let _ = calculate_tax(50.0);
    }
}
`)

	res, err := parseRust(ctx, "billing.rs", src)
	if err != nil {
		t.Fatalf("parseRust(billing.rs) error = %v", err)
	}
	if res.Language != "rust" {
		t.Fatalf("Language = %q, want rust", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	wantKinds := map[string]string{
		"Order":          "struct",
		"Currency":       "enum",
		"Taxable":        "interface",
		"new":            "function",
		"total":          "function",
		"calculate_tax":  "function",
		"checkout":       "function",
		"it_verifies_tax": "test",
		"test_prefix_fn": "test",
	}

	for name, wantKind := range wantKinds {
		sym, ok := byName[name]
		if !ok {
			t.Fatalf("missing rust symbol %q; got %v", name, byName)
		}
		if sym.Kind != wantKind {
			t.Fatalf("symbol %q kind = %q, want %q", name, sym.Kind, wantKind)
		}
		if sym.Language != "rust" {
			t.Fatalf("symbol %q language = %q, want rust", name, sym.Language)
		}
	}

	hasEdge := func(from, to string, kind store.EdgeKind) bool {
		for _, e := range res.Edges {
			if e.FromName == from && e.ToName == to && e.Kind == kind {
				return true
			}
		}
		return false
	}

	if !hasEdge("total", "calculate_tax", store.EdgeCalls) {
		t.Fatalf("missing calls edge total -> calculate_tax in %+v", res.Edges)
	}
	if !hasEdge("checkout", "new", store.EdgeCalls) {
		t.Fatalf("missing calls edge checkout -> new (scoped_identifier) in %+v", res.Edges)
	}
	if !hasEdge("checkout", "total", store.EdgeCalls) {
		t.Fatalf("missing calls edge checkout -> total (field_expression) in %+v", res.Edges)
	}
	if !hasEdge("it_verifies_tax", "new", store.EdgeVerifies) {
		t.Fatalf("missing verifies edge it_verifies_tax -> new in %+v", res.Edges)
	}
	if !hasEdge("it_verifies_tax", "total", store.EdgeVerifies) {
		t.Fatalf("missing verifies edge it_verifies_tax -> total in %+v", res.Edges)
	}
	if !hasEdge("it_verifies_tax", "calculate_tax", store.EdgeVerifies) {
		t.Fatalf("missing verifies edge it_verifies_tax -> calculate_tax in %+v", res.Edges)
	}
	if !hasEdge("test_prefix_fn", "calculate_tax", store.EdgeVerifies) {
		t.Fatalf("missing verifies edge test_prefix_fn -> calculate_tax in %+v", res.Edges)
	}
}

func TestParseRustFormattingInvarianceAndErrors(t *testing.T) {
	ctx := context.Background()

	compact := []byte("pub fn add(a: i32, b: i32) -> i32 { a + b }\n")
	spaced := []byte("\n// leading comment\npub fn add(a: i32, b: i32) -> i32 {\n    // inside comment\n    a + b\n}\n")

	r1, err := parseRust(ctx, "a.rs", compact)
	if err != nil {
		t.Fatalf("compact parseRust error = %v", err)
	}
	r2, err := parseRust(ctx, "b.rs", spaced)
	if err != nil {
		t.Fatalf("spaced parseRust error = %v", err)
	}
	if len(r1.Symbols) != 1 || len(r2.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(r1.Symbols), len(r2.Symbols))
	}
	if r1.Symbols[0].ContentHash != r2.Symbols[0].ContentHash {
		t.Fatalf("ContentHash changed on formatting/comments: %q != %q", r1.Symbols[0].ContentHash, r2.Symbols[0].ContentHash)
	}

	if _, err := parseRust(ctx, "broken.rs", []byte("pub fn broken( {")); !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
