package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseJavaSymbolsAndEdges(t *testing.T) {
	src := []byte(`package com.example.billing;

import org.junit.Test;

public interface Payable {
	double total();
}

public enum Currency {
	USD,
	EUR;

	public String label() {
		return name();
	}
}

public class Invoice implements Payable {
	private final double amount;

	public Invoice(double amount) {
		this.amount = normalize(amount);
	}

	private double normalize(double val) {
		return Math.max(0.0, val);
	}

	@Override
	public double total() {
		return computeTax(this.amount);
	}

	private double computeTax(double base) {
		return base * 1.1;
	}

	@Test
	public void verifyTotal() {
		Invoice inv = new Invoice(100.0);
		double t = inv.total();
		assertEquals(110.0, t);
	}

	public void testNormalize() {
		normalize(-5.0);
	}
}
`)

	res, err := parseJava(context.Background(), "src/Invoice.java", src)
	if err != nil {
		t.Fatalf("parseJava returned error: %v", err)
	}
	if res.Language != "java" {
		t.Fatalf("expected Language=java, got %q", res.Language)
	}

	wantSymbols := map[string]string{
		"Payable":       "interface",
		"total":         "method",
		"Currency":      "enum",
		"label":         "method",
		"Invoice":       "class",
		"normalize":     "method",
		"computeTax":    "method",
		"verifyTotal":   "test",
		"testNormalize": "test",
	}

	gotSymbols := make(map[string]store.Symbol, len(res.Symbols))
	hasConstructor := false
	for _, s := range res.Symbols {
		if s.Name == "Invoice" && s.Kind == "method" {
			hasConstructor = true
		} else {
			gotSymbols[s.Name] = s
		}
		if s.Language != "java" {
			t.Errorf("symbol %q has Language=%q, want java", s.Name, s.Language)
		}
		if s.FilePath != "src/Invoice.java" {
			t.Errorf("symbol %q has FilePath=%q, want src/Invoice.java", s.Name, s.FilePath)
		}
		if s.ContentHash == "" {
			t.Errorf("symbol %q has empty ContentHash", s.Name)
		}
	}

	if !hasConstructor {
		t.Errorf("missing expected constructor symbol Invoice with Kind=method")
	}

	for name, wantKind := range wantSymbols {
		sym, ok := gotSymbols[name]
		if !ok {
			t.Errorf("missing expected symbol %q", name)
			continue
		}
		if sym.Kind != wantKind {
			t.Errorf("symbol %q has Kind=%q, want %q", name, sym.Kind, wantKind)
		}
	}

	assertHasEdge(t, res.Edges, "Invoice", "normalize", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "normalize", "max", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "total", "computeTax", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "verifyTotal", "total", store.EdgeVerifies)
	assertHasEdge(t, res.Edges, "verifyTotal", "assertEquals", store.EdgeVerifies)
	assertHasEdge(t, res.Edges, "testNormalize", "normalize", store.EdgeVerifies)
}

func TestParseJavaContentHashInvarianceAndErrors(t *testing.T) {
	srcA := []byte(`
public class Greeter {
	public String greet(String name) { return "hi " + name; }
}
`)
	srcB := []byte(`
// leading line comment
public class Greeter {
	/* block comment */
	public String greet( String name ) {
		// inner comment
		return "hi " + name;
	}
}
`)

	resA, err := parseJava(context.Background(), "Greeter.java", srcA)
	if err != nil {
		t.Fatalf("parseJava srcA failed: %v", err)
	}
	resB, err := parseJava(context.Background(), "Greeter.java", srcB)
	if err != nil {
		t.Fatalf("parseJava srcB failed: %v", err)
	}
	if len(resA.Symbols) != 2 || len(resB.Symbols) != 2 {
		t.Fatalf("expected 2 symbols in both parses, got %d and %d", len(resA.Symbols), len(resB.Symbols))
	}
	for i := range resA.Symbols {
		if resA.Symbols[i].ContentHash != resB.Symbols[i].ContentHash {
			t.Errorf("symbol %q ContentHash not invariant to whitespace/comments: %s vs %s",
				resA.Symbols[i].Name, resA.Symbols[i].ContentHash, resB.Symbols[i].ContentHash)
		}
	}

	badJava := []byte(`public class Broken { public void oops( { } }`)
	if _, err := parseJava(context.Background(), "Broken.java", badJava); !errors.Is(err, ErrSyntaxParse) {
		t.Errorf("expected ErrSyntaxParse for Broken.java, got %v", err)
	}
}
