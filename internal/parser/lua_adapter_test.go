package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseLuaSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`
function add(a, b)
	return a + b
end

local function helper(x)
	return add(x, 1)
end

local M = {}

function M.compute(v)
	return helper(v)
end

function M:run(v)
	return self:compute(v)
end

function test_compute()
	return M.compute(10)
end
`)

	res, err := parseLua(ctx, "math.lua", src)
	if err != nil {
		t.Fatalf("parseLua error = %v", err)
	}
	if res.Language != "lua" {
		t.Fatalf("Language = %q, want lua", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	for _, want := range []string{"add", "helper", "M.compute", "M:run", "test_compute"} {
		if _, ok := byName[want]; !ok {
			t.Fatalf("missing symbol %q; got %+v", want, byName)
		}
	}
	if byName["add"].Kind != "function" {
		t.Fatalf("add kind = %q, want function", byName["add"].Kind)
	}
	if byName["helper"].Kind != "function" {
		t.Fatalf("helper kind = %q, want function", byName["helper"].Kind)
	}
	if byName["M.compute"].Kind != "method" {
		t.Fatalf("M.compute kind = %q, want method", byName["M.compute"].Kind)
	}
	if byName["M:run"].Kind != "method" {
		t.Fatalf("M:run kind = %q, want method", byName["M:run"].Kind)
	}
	if byName["test_compute"].Kind != "test" {
		t.Fatalf("test_compute kind = %q, want test", byName["test_compute"].Kind)
	}
	if byName["add"].Signature != "function add(a, b)" {
		t.Fatalf("add signature = %q, want %q", byName["add"].Signature, "function add(a, b)")
	}

	hasEdge := func(from, to string, kind store.EdgeKind) bool {
		for _, e := range res.Edges {
			if e.FromName == from && e.ToName == to && e.Kind == kind {
				return true
			}
		}
		return false
	}
	if !hasEdge("helper", "add", store.EdgeCalls) {
		t.Fatalf("missing helper -> add calls edge; got %+v", res.Edges)
	}
	if !hasEdge("M.compute", "helper", store.EdgeCalls) {
		t.Fatalf("missing M.compute -> helper calls edge; got %+v", res.Edges)
	}
	if !hasEdge("M:run", "compute", store.EdgeCalls) {
		t.Fatalf("missing M:run -> compute calls edge; got %+v", res.Edges)
	}
	if !hasEdge("test_compute", "compute", store.EdgeVerifies) {
		t.Fatalf("missing test_compute -> compute verifies edge; got %+v", res.Edges)
	}
}

func TestParseLuaHashInvariantToCommentsAndWhitespace(t *testing.T) {
	ctx := context.Background()
	compact := []byte("function add(a, b) return a + b end\n")
	spaced := []byte("-- header comment\nfunction add(a, b)\n\t--[[ block comment ]]\n\treturn a + b\nend\n")

	r1, err := parseLua(ctx, "a.lua", compact)
	if err != nil {
		t.Fatalf("compact parseLua error = %v", err)
	}
	r2, err := parseLua(ctx, "b.lua", spaced)
	if err != nil {
		t.Fatalf("spaced parseLua error = %v", err)
	}
	if len(r1.Symbols) != 1 || len(r2.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(r1.Symbols), len(r2.Symbols))
	}
	if r1.Symbols[0].ContentHash != r2.Symbols[0].ContentHash {
		t.Fatalf("ContentHash changed: %q != %q", r1.Symbols[0].ContentHash, r2.Symbols[0].ContentHash)
	}
}

func TestParseLuaSyntaxError(t *testing.T) {
	ctx := context.Background()
	if _, err := parseLua(ctx, "broken.lua", []byte("function broken(\n")); !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
