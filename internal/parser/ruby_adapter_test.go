package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseRubySymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`
module Billing
  class TaxService
    def self.rate
      0.1
    end

    def compute(amount)
      helper(amount) * self.rate
    end
  end
end

def helper(x)
  x + 1
end

def test_compute
  svc = Billing::TaxService.new
  svc.compute(100)
end
`)

	res, err := parseRuby(ctx, "billing.rb", src)
	if err != nil {
		t.Fatalf("parseRuby error = %v", err)
	}
	if res.Language != "ruby" {
		t.Fatalf("Language = %q, want ruby", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	for _, want := range []string{"Billing", "TaxService", "rate", "compute", "helper", "test_compute"} {
		if _, ok := byName[want]; !ok {
			t.Fatalf("missing symbol %q; got %+v", want, byName)
		}
	}
	if byName["Billing"].Kind != "module" {
		t.Fatalf("Billing kind = %q, want module", byName["Billing"].Kind)
	}
	if byName["TaxService"].Kind != "class" {
		t.Fatalf("TaxService kind = %q, want class", byName["TaxService"].Kind)
	}
	if byName["rate"].Kind != "method" {
		t.Fatalf("rate kind = %q, want method", byName["rate"].Kind)
	}
	if byName["compute"].Kind != "method" {
		t.Fatalf("compute kind = %q, want method", byName["compute"].Kind)
	}
	if byName["helper"].Kind != "function" {
		t.Fatalf("helper kind = %q, want function", byName["helper"].Kind)
	}
	if byName["test_compute"].Kind != "test" {
		t.Fatalf("test_compute kind = %q, want test", byName["test_compute"].Kind)
	}
	if byName["compute"].Signature != "def compute(amount)" {
		t.Fatalf("compute signature = %q, want %q", byName["compute"].Signature, "def compute(amount)")
	}

	hasEdge := func(from, to string, kind store.EdgeKind) bool {
		for _, e := range res.Edges {
			if e.FromName == from && e.ToName == to && e.Kind == kind {
				return true
			}
		}
		return false
	}
	if !hasEdge("compute", "helper", store.EdgeCalls) {
		t.Fatalf("missing compute -> helper calls edge; got %+v", res.Edges)
	}
	if !hasEdge("compute", "rate", store.EdgeCalls) {
		t.Fatalf("missing compute -> rate calls edge; got %+v", res.Edges)
	}
	if !hasEdge("test_compute", "compute", store.EdgeVerifies) {
		t.Fatalf("missing test_compute -> compute verifies edge; got %+v", res.Edges)
	}
}

func TestParseRubyHashInvariantToCommentsAndWhitespace(t *testing.T) {
	ctx := context.Background()
	compact := []byte("def add(a, b); a + b; end\n")
	spaced := []byte("# header comment\ndef add(a, b)\n  # inline comment\n  a + b\nend\n")

	r1, err := parseRuby(ctx, "a.rb", compact)
	if err != nil {
		t.Fatalf("compact parseRuby error = %v", err)
	}
	r2, err := parseRuby(ctx, "b.rb", spaced)
	if err != nil {
		t.Fatalf("spaced parseRuby error = %v", err)
	}
	if len(r1.Symbols) != 1 || len(r2.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(r1.Symbols), len(r2.Symbols))
	}
	if r1.Symbols[0].ContentHash != r2.Symbols[0].ContentHash {
		t.Fatalf("ContentHash changed: %q != %q", r1.Symbols[0].ContentHash, r2.Symbols[0].ContentHash)
	}
}

func TestParseRubySyntaxError(t *testing.T) {
	ctx := context.Background()
	if _, err := parseRuby(ctx, "broken.rb", []byte("def broken(\n")); !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
