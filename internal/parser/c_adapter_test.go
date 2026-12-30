package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseC_FunctionsStructsTypedefsAndCalls(t *testing.T) {
	src := []byte(`
struct Point {
	int x;
	int y;
};

typedef unsigned long ulong_t;

typedef struct Node {
	int value;
	struct Node *next;
} Node_t;

int helper(int v) {
	return v + 1;
}

int *compute(struct Point p) {
	int r = helper(p.x);
	return 0;
}

void test_compute(void) {
	struct Point p = {1, 2};
	compute(p);
}
`)

	res, err := parseC(context.Background(), "main.c", src)
	if err != nil {
		t.Fatalf("parseC failed: %v", err)
	}
	if res.Language != "c" {
		t.Fatalf("expected language c, got %q", res.Language)
	}

	syms := make(map[string]store.Symbol, len(res.Symbols))
	for _, s := range res.Symbols {
		syms[s.Kind+":"+s.Name] = s
	}

	if s, ok := syms["struct:Point"]; !ok {
		t.Fatalf("missing struct:Point; got %+v", res.Symbols)
	} else if s.Signature != "struct Point" {
		t.Fatalf("unexpected Point signature: %q", s.Signature)
	}

	if _, ok := syms["type:ulong_t"]; !ok {
		t.Fatalf("missing type:ulong_t; got %+v", res.Symbols)
	}

	if _, ok := syms["struct:Node"]; !ok {
		t.Fatalf("missing struct:Node; got %+v", res.Symbols)
	}
	if _, ok := syms["type:Node_t"]; !ok {
		t.Fatalf("missing type:Node_t; got %+v", res.Symbols)
	}

	if _, ok := syms["function:helper"]; !ok {
		t.Fatalf("missing function:helper; got %+v", res.Symbols)
	}
	if s, ok := syms["function:compute"]; !ok {
		t.Fatalf("missing function:compute; got %+v", res.Symbols)
	} else if s.Signature != "int *compute(struct Point p)" {
		t.Fatalf("unexpected compute signature: %q", s.Signature)
	}
	if _, ok := syms["test:test_compute"]; !ok {
		t.Fatalf("missing test:test_compute; got %+v", res.Symbols)
	}

	hasCall := func(from, to string, kind store.EdgeKind) bool {
		for _, e := range res.Edges {
			if e.FromName == from && e.ToName == to && e.Kind == kind {
				return true
			}
		}
		return false
	}

	if !hasCall("compute", "helper", store.EdgeCalls) {
		t.Fatalf("expected calls edge compute -> helper, got %+v", res.Edges)
	}
	if !hasCall("test_compute", "compute", store.EdgeVerifies) {
		t.Fatalf("expected verifies edge test_compute -> compute, got %+v", res.Edges)
	}
}

func TestParseC_HashInvariantToCommentsAndWhitespace(t *testing.T) {
	src1 := []byte(`
int add(int a, int b) {
	return a + b;
}
`)
	src2 := []byte(`
// leading comment
int   add(int a,
          int b) {
	/* block comment */
	return   a + b;
}
`)

	res1, err := parseC(context.Background(), "a.c", src1)
	if err != nil {
		t.Fatalf("parseC(src1) failed: %v", err)
	}
	res2, err := parseC(context.Background(), "a.c", src2)
	if err != nil {
		t.Fatalf("parseC(src2) failed: %v", err)
	}

	if len(res1.Symbols) != 1 || len(res2.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(res1.Symbols), len(res2.Symbols))
	}
	if res1.Symbols[0].ContentHash != res2.Symbols[0].ContentHash {
		t.Fatalf("expected identical ContentHash across comments/whitespace, got %s vs %s",
			res1.Symbols[0].ContentHash, res2.Symbols[0].ContentHash)
	}
}

func TestParseC_SyntaxError(t *testing.T) {
	src := []byte(`int broken( { return 1; `)
	_, err := parseC(context.Background(), "bad.c", src)
	if !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
