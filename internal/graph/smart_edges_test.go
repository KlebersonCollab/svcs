package graph_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

func TestSmartEdges_ImportsDisambiguateAndImplements(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenSQLite(ctx, filepath.Join(t.TempDir(), "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	// Two homonymous Format functions in different packages.
	pkgASyms, err := graph.IndexFile(ctx, st, "pkgA/fmt.go", []byte("package pkgA\n\nfunc Format() string { return \"A\" }\n"))
	if err != nil || len(pkgASyms) == 0 {
		t.Fatalf("IndexFile pkgA error = %v", err)
	}
	if _, err := graph.IndexFile(ctx, st, "pkgB/fmt.go", []byte("package pkgB\n\nfunc Format() string { return \"B\" }\n")); err != nil {
		t.Fatalf("IndexFile pkgB error = %v", err)
	}

	// Caller in app/main.go explicitly imports example.com/repo/pkgA.
	appSrc := "package main\n\nimport \"example.com/repo/pkgA\"\n\nfunc Main() string {\n\treturn pkgA.Format()\n}\n"
	appSyms, err := graph.IndexFile(ctx, st, "app/main.go", []byte(appSrc))
	if err != nil || len(appSyms) == 0 {
		t.Fatalf("IndexFile app/main.go error = %v", err)
	}

	edges, err := st.GetEdgesFrom(ctx, appSyms[0].ID)
	if err != nil || len(edges) != 1 {
		t.Fatalf("expected 1 edge from Main, got %+v (err=%v)", edges, err)
	}
	if edges[0].ToID != pkgASyms[0].ID {
		t.Fatalf("expected import-aware edge to pkgA/fmt.go (%s), got %s", pkgASyms[0].ID, edges[0].ToID)
	}

	// TypeScript implements edge extraction.
	tsSrc := `import { Store } from "./store";
interface Repo { save(): void; }
class SqlRepo implements Repo {
	save(): void {}
}
`
	tsParsed, err := parser.ParseFile(ctx, "repo.ts", []byte(tsSrc))
	if err != nil {
		t.Fatalf("ParseFile(repo.ts) error = %v", err)
	}
	if len(tsParsed.Imports) == 0 {
		t.Fatalf("expected ParseResult.Imports populated for TS")
	}
	hasImpl := false
	for _, e := range tsParsed.Edges {
		if e.Kind == store.EdgeImplements && e.FromName == "SqlRepo" && e.ToName == "Repo" {
			hasImpl = true
		}
	}
	if !hasImpl {
		t.Fatalf("expected EdgeImplements SqlRepo -> Repo, got %+v", tsParsed.Edges)
	}
}
