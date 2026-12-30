package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseBashSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`#!/usr/bin/env bash

helper() {
	echo "ok"
}

function build_app {
	helper
	go build ./...
}

test_build_app() {
	build_app
}
`)

	res, err := parseBash(ctx, "build.sh", src)
	if err != nil {
		t.Fatalf("parseBash error = %v", err)
	}
	if res.Language != "bash" {
		t.Fatalf("Language = %q, want bash", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	for _, want := range []string{"helper", "build_app", "test_build_app"} {
		if _, ok := byName[want]; !ok {
			t.Fatalf("missing symbol %q; got %+v", want, byName)
		}
	}
	if byName["helper"].Kind != "function" {
		t.Fatalf("helper kind = %q, want function", byName["helper"].Kind)
	}
	if byName["build_app"].Kind != "function" {
		t.Fatalf("build_app kind = %q, want function", byName["build_app"].Kind)
	}
	if byName["test_build_app"].Kind != "test" {
		t.Fatalf("test_build_app kind = %q, want test", byName["test_build_app"].Kind)
	}
	if byName["helper"].Signature != "helper()" {
		t.Fatalf("helper signature = %q, want %q", byName["helper"].Signature, "helper()")
	}
	if byName["build_app"].Signature != "function build_app" {
		t.Fatalf("build_app signature = %q, want %q", byName["build_app"].Signature, "function build_app")
	}

	hasEdge := func(from, to string, kind store.EdgeKind) bool {
		for _, e := range res.Edges {
			if e.FromName == from && e.ToName == to && e.Kind == kind {
				return true
			}
		}
		return false
	}
	if !hasEdge("helper", "echo", store.EdgeCalls) {
		t.Fatalf("missing helper -> echo calls edge; got %+v", res.Edges)
	}
	if !hasEdge("build_app", "helper", store.EdgeCalls) {
		t.Fatalf("missing build_app -> helper calls edge; got %+v", res.Edges)
	}
	if !hasEdge("build_app", "go", store.EdgeCalls) {
		t.Fatalf("missing build_app -> go calls edge; got %+v", res.Edges)
	}
	if !hasEdge("test_build_app", "build_app", store.EdgeVerifies) {
		t.Fatalf("missing test_build_app -> build_app verifies edge; got %+v", res.Edges)
	}
}

func TestParseBashHashInvariantToCommentsAndWhitespace(t *testing.T) {
	ctx := context.Background()
	compact := []byte("greet() { echo \"$1\"; }\n")
	spaced := []byte("# header comment\ngreet() {\n\t# inline comment\n\techo \"$1\"\n}\n")

	r1, err := parseBash(ctx, "a.sh", compact)
	if err != nil {
		t.Fatalf("compact parseBash error = %v", err)
	}
	r2, err := parseBash(ctx, "b.sh", spaced)
	if err != nil {
		t.Fatalf("spaced parseBash error = %v", err)
	}
	if len(r1.Symbols) != 1 || len(r2.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(r1.Symbols), len(r2.Symbols))
	}
	if r1.Symbols[0].ContentHash != r2.Symbols[0].ContentHash {
		t.Fatalf("ContentHash changed: %q != %q", r1.Symbols[0].ContentHash, r2.Symbols[0].ContentHash)
	}
}

func TestParseBashSyntaxError(t *testing.T) {
	ctx := context.Background()
	if _, err := parseBash(ctx, "broken.sh", []byte("broken() {\n  echo \"unclosed\n")); !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
