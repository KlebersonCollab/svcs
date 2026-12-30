package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseJS_ExtractsSymbolsAndEdges(t *testing.T) {
	src := []byte(`
function helper(x) {
	return x * 2;
}

export function exportedFn(a, b) {
	const v = helper(a);
	return console.log(v + b);
}

const arrowFn = (n) => {
	return helper(n);
};

export const exportedArrow = (n) => helper(n);

var exprFn = function(z) {
	return helper(z);
};

function test_addition() {
	return helper(1);
}

export class Greeter {
	constructor(name) {
		this.name = name;
	}

	greet() {
		return helper(this.name);
	}
}
`)

	res, err := parseJS(context.Background(), "app.js", src)
	if err != nil {
		t.Fatalf("parseJS failed: %v", err)
	}
	if res.Language != "javascript" {
		t.Fatalf("expected language javascript, got %q", res.Language)
	}

	syms := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		syms[s.Name] = s
	}

	expectedKinds := map[string]string{
		"helper":        "function",
		"exportedFn":    "function",
		"arrowFn":       "function",
		"exportedArrow": "function",
		"exprFn":        "function",
		"test_addition": "test",
		"Greeter":       "class",
		"constructor":   "method",
		"greet":         "method",
	}

	for name, wantKind := range expectedKinds {
		sym, ok := syms[name]
		if !ok {
			t.Errorf("missing expected symbol %q", name)
			continue
		}
		if sym.Kind != wantKind {
			t.Errorf("symbol %q: expected kind %q, got %q", name, wantKind, sym.Kind)
		}
		if sym.Language != "javascript" {
			t.Errorf("symbol %q: expected language javascript, got %q", name, sym.Language)
		}
		if sym.ContentHash == "" {
			t.Errorf("symbol %q: empty ContentHash", name)
		}
		if sym.StartLine <= 0 || sym.EndLine < sym.StartLine {
			t.Errorf("symbol %q: invalid line range %d..%d", name, sym.StartLine, sym.EndLine)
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

	if !hasEdge("exportedFn", "helper", store.EdgeCalls) {
		t.Errorf("expected calls edge exportedFn -> helper, got %+v", res.Edges)
	}
	if !hasEdge("exportedFn", "log", store.EdgeCalls) {
		t.Errorf("expected calls edge exportedFn -> log (member_expression), got %+v", res.Edges)
	}
	if !hasEdge("arrowFn", "helper", store.EdgeCalls) {
		t.Errorf("expected calls edge arrowFn -> helper, got %+v", res.Edges)
	}
	if !hasEdge("exportedArrow", "helper", store.EdgeCalls) {
		t.Errorf("expected calls edge exportedArrow -> helper, got %+v", res.Edges)
	}
	if !hasEdge("exprFn", "helper", store.EdgeCalls) {
		t.Errorf("expected calls edge exprFn -> helper, got %+v", res.Edges)
	}
	if !hasEdge("greet", "helper", store.EdgeCalls) {
		t.Errorf("expected calls edge greet -> helper, got %+v", res.Edges)
	}
	if !hasEdge("test_addition", "helper", store.EdgeVerifies) {
		t.Errorf("expected verifies edge test_addition -> helper, got %+v", res.Edges)
	}
}

func TestParseJS_ContentHashInvariantToCommentsAndWhitespace(t *testing.T) {
	srcA := []byte(`
function compute(a, b) {
	return a + b;
}
`)
	srcB := []byte(`
// leading comment
function compute(  a,   b  ) {
	/* block comment */
	return   a + b; // trailing comment
}
`)

	resA, err := parseJS(context.Background(), "a.js", srcA)
	if err != nil {
		t.Fatalf("parseJS srcA failed: %v", err)
	}
	resB, err := parseJS(context.Background(), "b.js", srcB)
	if err != nil {
		t.Fatalf("parseJS srcB failed: %v", err)
	}

	if len(resA.Symbols) != 1 || len(resB.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(resA.Symbols), len(resB.Symbols))
	}
	if resA.Symbols[0].ContentHash != resB.Symbols[0].ContentHash {
		t.Fatalf("expected identical ContentHash, got %s vs %s", resA.Symbols[0].ContentHash, resB.Symbols[0].ContentHash)
	}
}

func TestParseJS_SyntaxError(t *testing.T) {
	badSrc := []byte(`function broken( { return ;`)
	_, err := parseJS(context.Background(), "bad.js", badSrc)
	if err == nil {
		t.Fatal("expected syntax error, got nil")
	}
	if !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
