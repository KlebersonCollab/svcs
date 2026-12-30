package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParsePHPSymbolsAndEdges(t *testing.T) {
	src := []byte(`<?php

interface Repository {
	public function find(int $id): ?string;
}

trait Timestampable {
	public function touch(): void {
		recordTime();
	}
}

function helper(string $x): string {
	return trim($x);
}

function test_helper_trims(): void {
	helper(" a ");
}

class UserService implements Repository {
	public function find(int $id): ?string {
		return Database::query($id);
	}

	public function process(string $input): string {
		$this->find(1);
		return helper($input);
	}

	public function testProcessCallsHelper(): void {
		$this->process("ok");
	}
}
`)

	res, err := parsePHP(context.Background(), "src/UserService.php", src)
	if err != nil {
		t.Fatalf("parsePHP returned error: %v", err)
	}
	if res.Language != "php" {
		t.Fatalf("expected Language=php, got %q", res.Language)
	}

	wantSymbols := map[string]string{
		"Repository":            "interface",
		"Timestampable":         "interface",
		"touch":                 "method",
		"helper":                "function",
		"test_helper_trims":     "test",
		"UserService":           "class",
		"find":                  "method",
		"process":               "method",
		"testProcessCallsHelper": "test",
	}

	gotSymbols := make(map[string]store.Symbol, len(res.Symbols))
	for _, s := range res.Symbols {
		gotSymbols[s.Name] = s
		if s.Language != "php" {
			t.Errorf("symbol %q has Language=%q, want php", s.Name, s.Language)
		}
		if s.FilePath != "src/UserService.php" {
			t.Errorf("symbol %q has FilePath=%q, want src/UserService.php", s.Name, s.FilePath)
		}
		if s.ContentHash == "" {
			t.Errorf("symbol %q has empty ContentHash", s.Name)
		}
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

	assertHasEdge(t, res.Edges, "touch", "recordTime", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "helper", "trim", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "test_helper_trims", "helper", store.EdgeVerifies)
	assertHasEdge(t, res.Edges, "find", "query", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "process", "find", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "process", "helper", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "testProcessCallsHelper", "process", store.EdgeVerifies)
}

func TestParsePHPContentHashInvarianceAndErrors(t *testing.T) {
	srcA := []byte(`<?php
function greet(string $name): string { return "hi " . $name; }
`)
	srcB := []byte(`<?php
// leading comment
function greet( string $name ): string {
	/* block comment */
	return "hi " . $name;
}
`)

	resA, err := parsePHP(context.Background(), "greet.php", srcA)
	if err != nil {
		t.Fatalf("parsePHP srcA failed: %v", err)
	}
	resB, err := parsePHP(context.Background(), "greet.php", srcB)
	if err != nil {
		t.Fatalf("parsePHP srcB failed: %v", err)
	}
	if len(resA.Symbols) != 1 || len(resB.Symbols) != 1 {
		t.Fatalf("expected 1 symbol in both parses, got %d and %d", len(resA.Symbols), len(resB.Symbols))
	}
	if resA.Symbols[0].ContentHash != resB.Symbols[0].ContentHash {
		t.Errorf("ContentHash not invariant to whitespace/comments: %s vs %s",
			resA.Symbols[0].ContentHash, resB.Symbols[0].ContentHash)
	}

	badPHP := []byte(`<?php function broken( {`)
	if _, err := parsePHP(context.Background(), "bad.php", badPHP); !errors.Is(err, ErrSyntaxParse) {
		t.Errorf("expected ErrSyntaxParse for bad.php, got %v", err)
	}
}
