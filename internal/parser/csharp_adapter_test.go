package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseCSharpSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`using System;

namespace Billing
{
    public enum Currency
    {
        USD,
        EUR
    }

    public struct Money
    {
        public decimal Amount;
    }

    public interface ITaxCalculator
    {
        decimal Calculate(decimal amount);
    }

    public class TaxService : ITaxCalculator
    {
        public decimal Calculate(decimal amount)
        {
            return ApplyRate(amount);
        }

        private decimal ApplyRate(decimal amount) => amount * 0.1m;
    }

    public class TaxServiceTests
    {
        [Fact]
        public void ShouldComputeTax()
        {
            var svc = new TaxService();
            var total = svc.Calculate(100m);
        }
    }
}
`)

	res, err := parseCSharp(ctx, "Billing.cs", src)
	if err != nil {
		t.Fatalf("parseCSharp(Billing.cs) error = %v", err)
	}
	if res.Language != "csharp" {
		t.Fatalf("Language = %q, want csharp", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	expectedKinds := map[string]string{
		"Currency":        "enum",
		"Money":           "struct",
		"ITaxCalculator":  "interface",
		"TaxService":      "class",
		"ApplyRate":       "method",
		"TaxServiceTests": "class",
		"ShouldComputeTax": "test",
	}
	for name, wantKind := range expectedKinds {
		sym, ok := byName[name]
		if !ok {
			t.Fatalf("missing symbol %q; got %v", name, byName)
		}
		if sym.Kind != wantKind {
			t.Fatalf("symbol %q kind = %q, want %q", name, sym.Kind, wantKind)
		}
	}

	var hasCall, hasVerify bool
	for _, e := range res.Edges {
		if e.FromName == "Calculate" && e.ToName == "ApplyRate" && e.Kind == store.EdgeCalls {
			hasCall = true
		}
		if e.FromName == "ShouldComputeTax" && e.ToName == "Calculate" && e.Kind == store.EdgeVerifies {
			hasVerify = true
		}
	}
	if !hasCall || !hasVerify {
		t.Fatalf("expected calls (Calculate->ApplyRate) and verifies (ShouldComputeTax->Calculate) edges, got %+v", res.Edges)
	}
}

func TestParseCSharpFileScopedNamespace(t *testing.T) {
	ctx := context.Background()
	src := []byte(`namespace Billing.Core;

public class OrderProcessor
{
    public void Process()
    {
        Validate();
    }

    private void Validate() {}
}
`)

	res, err := parseCSharp(ctx, "OrderProcessor.cs", src)
	if err != nil {
		t.Fatalf("parseCSharp(OrderProcessor.cs) error = %v", err)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}
	for _, want := range []string{"OrderProcessor", "Process", "Validate"} {
		if _, ok := byName[want]; !ok {
			t.Fatalf("missing symbol %q in file-scoped namespace", want)
		}
	}

	var hasCall bool
	for _, e := range res.Edges {
		if e.FromName == "Process" && e.ToName == "Validate" && e.Kind == store.EdgeCalls {
			hasCall = true
		}
	}
	if !hasCall {
		t.Fatalf("expected Process -> Validate call edge, got %+v", res.Edges)
	}
}

func TestParseCSharpContentHashInvariance(t *testing.T) {
	ctx := context.Background()
	srcA := []byte(`namespace Demo {
    public class Calc {
        public int Add(int a, int b) {
            return a + b;
        }
    }
}
`)
	srcB := []byte(`namespace Demo {
    // Leading class comment
    public class Calc {
        /* Multi-line
           method comment */
        public int Add(int a, int b)
        {
            // inline comment
            return a + b;
        }
    }
}
`)

	resA, err := parseCSharp(ctx, "Calc.cs", srcA)
	if err != nil {
		t.Fatalf("parseCSharp(srcA) error = %v", err)
	}
	resB, err := parseCSharp(ctx, "Calc.cs", srcB)
	if err != nil {
		t.Fatalf("parseCSharp(srcB) error = %v", err)
	}

	hashesA := make(map[string]string)
	for _, s := range resA.Symbols {
		hashesA[s.Name] = s.ContentHash
	}
	hashesB := make(map[string]string)
	for _, s := range resB.Symbols {
		hashesB[s.Name] = s.ContentHash
	}

	for _, name := range []string{"Calc", "Add"} {
		if hashesA[name] == "" || hashesA[name] != hashesB[name] {
			t.Fatalf("ContentHash mismatch for %q: %q vs %q", name, hashesA[name], hashesB[name])
		}
	}
}

func TestParseCSharpSyntaxError(t *testing.T) {
	ctx := context.Background()
	src := []byte(`namespace Broken {
    public class Foo {
        public void Bar( {
        }
    }
}
`)

	_, err := parseCSharp(ctx, "Broken.cs", src)
	if !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
