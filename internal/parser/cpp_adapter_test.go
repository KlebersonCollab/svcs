package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseCPPSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`namespace billing {

struct Order {
	double amount;
	double total() {
		return amount;
	}
};

class TaxService {
public:
	double compute(Order o) {
		return calculate_tax(o.total());
	}
};

double calculate_tax(double amount) {
	return amount * 0.1;
}

} // namespace billing

double checkout(billing::Order o) {
	billing::TaxService svc;
	return svc.compute(o);
}

void test_calculate_tax() {
	billing::calculate_tax(100.0);
}

TEST(BillingTest, ComputesTax) {
	billing::calculate_tax(50.0);
}
`)

	res, err := parseCPP(ctx, "billing.cpp", src)
	if err != nil {
		t.Fatalf("parseCPP(billing.cpp) error = %v", err)
	}
	if res.Language != "cpp" {
		t.Fatalf("Language = %q, want cpp", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	wantKinds := map[string]string{
		"Order":              "struct",
		"total":              "method",
		"TaxService":         "class",
		"compute":            "method",
		"calculate_tax":      "function",
		"checkout":           "function",
		"test_calculate_tax": "test",
		"TEST":               "test",
	}
	for name, wantKind := range wantKinds {
		sym, ok := byName[name]
		if !ok {
			t.Fatalf("missing symbol %q; got %v", name, byName)
		}
		if sym.Kind != wantKind {
			t.Fatalf("symbol %q kind = %q, want %q", name, sym.Kind, wantKind)
		}
		if sym.Language != "cpp" {
			t.Fatalf("symbol %q language = %q, want cpp", name, sym.Language)
		}
	}

	var hasComputeToCalc, hasCheckoutToCompute, hasTestVerify, hasGTestVerify bool
	for _, e := range res.Edges {
		if e.FromName == "compute" && e.ToName == "calculate_tax" && e.Kind == store.EdgeCalls {
			hasComputeToCalc = true
		}
		if e.FromName == "checkout" && e.ToName == "compute" && e.Kind == store.EdgeCalls {
			hasCheckoutToCompute = true
		}
		if e.FromName == "test_calculate_tax" && e.ToName == "calculate_tax" && e.Kind == store.EdgeVerifies {
			hasTestVerify = true
		}
		if e.FromName == "TEST" && e.ToName == "calculate_tax" && e.Kind == store.EdgeVerifies {
			hasGTestVerify = true
		}
	}
	if !hasComputeToCalc || !hasCheckoutToCompute {
		t.Fatalf("expected calls edges compute->calculate_tax and checkout->compute, got %+v", res.Edges)
	}
	if !hasTestVerify || !hasGTestVerify {
		t.Fatalf("expected verifies edges from test_calculate_tax and TEST, got %+v", res.Edges)
	}
}

func TestParseCPPContentHashInvariance(t *testing.T) {
	ctx := context.Background()

	compact := []byte("int add(int a, int b) { return a + b; }\n")
	commented := []byte(`/* block comment */
int add(int a, int b) {
	// line comment
	return a + b;
}
`)

	r1, err := parseCPP(ctx, "math.cpp", compact)
	if err != nil {
		t.Fatalf("parseCPP(compact) error = %v", err)
	}
	r2, err := parseCPP(ctx, "math.cpp", commented)
	if err != nil {
		t.Fatalf("parseCPP(commented) error = %v", err)
	}

	if len(r1.Symbols) != 1 || len(r2.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(r1.Symbols), len(r2.Symbols))
	}
	if r1.Symbols[0].ContentHash != r2.Symbols[0].ContentHash {
		t.Fatalf("ContentHash mismatch across whitespace/comments: %q vs %q", r1.Symbols[0].ContentHash, r2.Symbols[0].ContentHash)
	}
}

func TestParseCPPSyntaxError(t *testing.T) {
	ctx := context.Background()
	bad := []byte("int broken( { return 1; }\n")

	_, err := parseCPP(ctx, "broken.cpp", bad)
	if !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("parseCPP(broken.cpp) error = %v, want ErrSyntaxParse", err)
	}
}
