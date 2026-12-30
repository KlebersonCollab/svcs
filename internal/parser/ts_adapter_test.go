package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseTSSymbolsAndEdges(t *testing.T) {
	src := []byte(`
export interface Config {
	port: number;
}

export type Handler = (req: string) => void;

export enum Mode {
	Dev = "dev",
	Prod = "prod",
}

function helper(x: number): number {
	return x + 1;
}

export const arrowFn = (a: number, b: number): number => {
	return helper(a) + b;
};

const exprFn = function(msg: string): void {
	console.log(msg);
};

export class Service {
	private cfg: Config;

	constructor(cfg: Config) {
		this.cfg = cfg;
	}

	run(input: string): number {
		exprFn(input);
		return arrowFn(this.cfg.port, 1);
	}
}
`)

	res, err := parseTS(context.Background(), "src/service.ts", src, false)
	if err != nil {
		t.Fatalf("parseTS returned error: %v", err)
	}
	if res.Language != "typescript" {
		t.Fatalf("expected Language=typescript, got %q", res.Language)
	}

	wantSymbols := map[string]string{
		"Config":      "interface",
		"Handler":     "type",
		"Mode":        "enum",
		"helper":      "function",
		"arrowFn":     "function",
		"exprFn":      "function",
		"Service":     "class",
		"constructor": "method",
		"run":         "method",
	}

	gotSymbols := make(map[string]store.Symbol, len(res.Symbols))
	for _, s := range res.Symbols {
		gotSymbols[s.Name] = s
		if s.Language != "typescript" {
			t.Errorf("symbol %q has Language=%q, want typescript", s.Name, s.Language)
		}
		if s.FilePath != "src/service.ts" {
			t.Errorf("symbol %q has FilePath=%q, want src/service.ts", s.Name, s.FilePath)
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

	assertHasEdge(t, res.Edges, "arrowFn", "helper", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "exprFn", "log", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "run", "exprFn", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "run", "arrowFn", store.EdgeCalls)
}

func TestParseTSXComponentsAndEdges(t *testing.T) {
	src := []byte(`
interface ButtonProps {
	label: string;
	onClick: () => void;
}

export function PrimaryButton({ label, onClick }: ButtonProps) {
	trackRender(label);
	return <button onClick={onClick}>{label}</button>;
}

export const Badge = ({ text }: { text: string }) => {
	const formatted = formatText(text);
	return <span className="badge">{formatted}</span>;
};
`)

	res, err := parseTS(context.Background(), "src/Button.tsx", src, true)
	if err != nil {
		t.Fatalf("parseTS (tsx) returned error: %v", err)
	}
	if res.Language != "typescript" {
		t.Fatalf("expected Language=typescript, got %q", res.Language)
	}

	wantSymbols := map[string]string{
		"ButtonProps":   "interface",
		"PrimaryButton": "function",
		"Badge":         "function",
	}

	gotSymbols := make(map[string]string, len(res.Symbols))
	for _, s := range res.Symbols {
		gotSymbols[s.Name] = s.Kind
	}

	for name, wantKind := range wantSymbols {
		if gotKind, ok := gotSymbols[name]; !ok {
			t.Errorf("missing expected TSX symbol %q", name)
		} else if gotKind != wantKind {
			t.Errorf("TSX symbol %q has Kind=%q, want %q", name, gotKind, wantKind)
		}
	}

	assertHasEdge(t, res.Edges, "PrimaryButton", "trackRender", store.EdgeCalls)
	assertHasEdge(t, res.Edges, "Badge", "formatText", store.EdgeCalls)
}

func TestParseTSContentHashInvarianceAndErrors(t *testing.T) {
	srcA := []byte(`export function greet(name: string): string { return "hi " + name; }`)
	srcB := []byte(`
// leading comment
export function greet( name: string ): string {
	/* block comment */
	return "hi " + name;
}
`)

	resA, err := parseTS(context.Background(), "greet.ts", srcA, false)
	if err != nil {
		t.Fatalf("parseTS srcA failed: %v", err)
	}
	resB, err := parseTS(context.Background(), "greet.ts", srcB, false)
	if err != nil {
		t.Fatalf("parseTS srcB failed: %v", err)
	}
	if len(resA.Symbols) != 1 || len(resB.Symbols) != 1 {
		t.Fatalf("expected 1 symbol in both parses, got %d and %d", len(resA.Symbols), len(resB.Symbols))
	}
	if resA.Symbols[0].ContentHash != resB.Symbols[0].ContentHash {
		t.Errorf("ContentHash not invariant to whitespace/comments: %s vs %s",
			resA.Symbols[0].ContentHash, resB.Symbols[0].ContentHash)
	}

	tsxA := []byte(`export const Card = () => <div>ok</div>;`)
	tsxC := []byte(`
// comment
export const Card = () =>   <div>ok</div>
`)
	resTA, err := parseTS(context.Background(), "Card.tsx", tsxA, true)
	if err != nil {
		t.Fatalf("parseTS tsxA failed: %v", err)
	}
	resTC, err := parseTS(context.Background(), "Card.tsx", tsxC, true)
	if err != nil {
		t.Fatalf("parseTS tsxC failed: %v", err)
	}
	if resTA.Symbols[0].ContentHash != resTC.Symbols[0].ContentHash {
		t.Errorf("TSX ContentHash not invariant to whitespace/comments: %s vs %s",
			resTA.Symbols[0].ContentHash, resTC.Symbols[0].ContentHash)
	}

	badTS := []byte(`export function broken(: void {`)
	if _, err := parseTS(context.Background(), "bad.ts", badTS, false); !errors.Is(err, ErrSyntaxParse) {
		t.Errorf("expected ErrSyntaxParse for bad.ts, got %v", err)
	}

	badTSX := []byte(`export const Broken = () => <div><span></div>;`)
	if _, err := parseTS(context.Background(), "bad.tsx", badTSX, true); !errors.Is(err, ErrSyntaxParse) {
		t.Errorf("expected ErrSyntaxParse for bad.tsx, got %v", err)
	}
}

func assertHasEdge(t *testing.T, edges []RawEdge, from, to string, kind store.EdgeKind) {
	t.Helper()
	for _, e := range edges {
		if e.FromName == from && e.ToName == to && e.Kind == kind {
			return
		}
	}
	t.Errorf("expected edge %s -[%s]-> %s not found in %+v", from, kind, to, edges)
}
