package parser_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

func TestParseGoSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`package billing

type Order struct {
	Amount float64
}

func CalculateTax(amount float64) float64 {
	return amount * 0.1
}

func Checkout(o Order) float64 {
	return CalculateTax(o.Amount)
}

func TestCalculateTax(t *testing.T) {
	_ = CalculateTax(100)
}
`)

	res, err := parser.ParseFile(ctx, "billing.go", src)
	if err != nil {
		t.Fatalf("ParseFile(billing.go) error = %v", err)
	}
	if res.Language != "go" {
		t.Fatalf("Language = %q, want go", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	for _, want := range []string{"Order", "CalculateTax", "Checkout", "TestCalculateTax"} {
		if _, ok := byName[want]; !ok {
			t.Fatalf("missing symbol %q; got %v", want, byName)
		}
	}
	if byName["TestCalculateTax"].Kind != "test" {
		t.Fatalf("TestCalculateTax kind = %q, want test", byName["TestCalculateTax"].Kind)
	}

	var hasCall, hasVerify bool
	for _, e := range res.Edges {
		if e.FromName == "Checkout" && e.ToName == "CalculateTax" && e.Kind == store.EdgeCalls {
			hasCall = true
		}
		if e.FromName == "TestCalculateTax" && e.ToName == "CalculateTax" && e.Kind == store.EdgeVerifies {
			hasVerify = true
		}
	}
	if !hasCall || !hasVerify {
		t.Fatalf("expected calls and verifies edges, got %+v", res.Edges)
	}
}

func TestParsePythonSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`class TaxService:
    def compute(self, amount: float) -> float:
        return amount * 0.2

def calculate_tax(amount: float) -> float:
    return amount * 0.1

def test_calculate_tax():
    assert calculate_tax(100.0) == 10.0
`)

	res, err := parser.ParseFile(ctx, "tax.py", src)
	if err != nil {
		t.Fatalf("ParseFile(tax.py) error = %v", err)
	}
	if res.Language != "python" {
		t.Fatalf("Language = %q, want python", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}
	for _, want := range []string{"TaxService", "calculate_tax", "test_calculate_tax"} {
		if _, ok := byName[want]; !ok {
			t.Fatalf("missing python symbol %q", want)
		}
	}
	if byName["test_calculate_tax"].Kind != "test" {
		t.Fatalf("test_calculate_tax kind = %q, want test", byName["test_calculate_tax"].Kind)
	}

	var hasVerify bool
	for _, e := range res.Edges {
		if e.FromName == "test_calculate_tax" && e.ToName == "calculate_tax" && e.Kind == store.EdgeVerifies {
			hasVerify = true
		}
	}
	if !hasVerify {
		t.Fatalf("expected verifies edge in python, got %+v", res.Edges)
	}
}

func TestParseFormattingInvarianceAndErrors(t *testing.T) {
	ctx := context.Background()

	compact := []byte("package p\nfunc Add(a int, b int) int { return a + b }\n")
	spaced := []byte("package p\n\n// comment\nfunc Add(a int, b int) int {\n\treturn a + b\n}\n")

	r1, err := parser.ParseFile(ctx, "a.go", compact)
	if err != nil {
		t.Fatalf("compact parse error = %v", err)
	}
	r2, err := parser.ParseFile(ctx, "b.go", spaced)
	if err != nil {
		t.Fatalf("spaced parse error = %v", err)
	}
	if r1.Symbols[0].ContentHash != r2.Symbols[0].ContentHash {
		t.Fatalf("ContentHash changed on formatting: %q != %q", r1.Symbols[0].ContentHash, r2.Symbols[0].ContentHash)
	}

	if _, err := parser.ParseFile(ctx, "bad.xyz", []byte("fn foo() {}")); !errors.Is(err, parser.ErrUnsupportedLanguage) {
		t.Fatalf("expected ErrUnsupportedLanguage, got %v", err)
	}
	if _, err := parser.ParseFile(ctx, "broken.go", []byte("package p\nfunc Broken( {")); !errors.Is(err, parser.ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}

func TestParseGoTypeDeclarationBody(t *testing.T) {
	ctx := context.Background()
	src := []byte(`package p

type Rule struct {
	Pattern string
}

type Kind string

type (
	Alpha int
	Beta  string
)
`)
	res, err := parser.ParseFile(ctx, "types.go", src)
	if err != nil {
		t.Fatalf("ParseFile(types.go) error = %v", err)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	if got := byName["Rule"].Body; got != "type Rule struct {\n\tPattern string\n}" {
		t.Fatalf("standalone struct Body = %q, want prefix 'type Rule struct ...'", got)
	}
	if got := byName["Kind"].Body; got != "type Kind string" {
		t.Fatalf("standalone alias Body = %q, want %q", got, "type Kind string")
	}
	if got := byName["Alpha"].Body; got != "Alpha int" {
		t.Fatalf("grouped Alpha Body = %q, want %q", got, "Alpha int")
	}
	if got := byName["Beta"].Body; got != "Beta  string" {
		t.Fatalf("grouped Beta Body = %q, want %q", got, "Beta  string")
	}
}
