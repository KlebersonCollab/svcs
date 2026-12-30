package invariants_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/invariants"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func TestCheckNamespace_ForbiddenEdgeAndProtectedSignature(t *testing.T) {
	ctx := context.Background()
	repoDir := t.TempDir()

	svcsDir := filepath.Join(repoDir, ".svcs")
	if err := os.MkdirAll(svcsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	invJSON := `{
  "forbidden_edges": [
    {
      "from_path_prefix": "internal/domain/",
      "to_path_prefix": "internal/infra/",
      "kind": "calls",
      "message": "domain must not call infra directly"
    }
  ],
  "protected_signatures": [
    {
      "symbol_name": "Save",
      "file_path_prefix": "internal/infra/",
      "message": "Save contract is frozen"
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(svcsDir, "invariants.json"), []byte(invJSON), 0o644); err != nil {
		t.Fatalf("write invariants.json error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(svcsDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	mgr, err := namespace.OpenManager(ctx, filepath.Join(svcsDir, "ns.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	defer mgr.Close()

	domainSyms, err := graph.IndexFile(ctx, st, "internal/domain/svc.go", []byte("package domain\n\nfunc Run() int {\n\treturn 1\n}\n"))
	if err != nil || len(domainSyms) == 0 {
		t.Fatalf("IndexFile domain error = %v", err)
	}
	infraSyms, err := graph.IndexFile(ctx, st, "internal/infra/repo.go", []byte("package infra\n\nfunc Save() int {\n\treturn 2\n}\n"))
	if err != nil || len(infraSyms) == 0 {
		t.Fatalf("IndexFile infra error = %v", err)
	}

	if _, err := mgr.Fork(ctx, "ns-violate", ""); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-violate", domainSyms[0].ID, "func Run() int {\n\treturn Save()\n}"); err != nil {
		t.Fatalf("PatchSymbol domain error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "ns-violate", infraSyms[0].ID, "func Save(force bool) int {\n\treturn 2\n}"); err != nil {
		t.Fatalf("PatchSymbol infra error = %v", err)
	}

	violations, err := invariants.CheckNamespace(ctx, mgr, "ns-violate", repoDir)
	if err != nil {
		t.Fatalf("CheckNamespace error = %v", err)
	}
	if len(violations) != 2 {
		t.Fatalf("expected 2 invariant violations (forbidden_edge + protected_signature), got %+v", violations)
	}

	// Missing invariants.json is a no-op.
	emptyViolations, err := invariants.CheckNamespace(ctx, mgr, "ns-violate", t.TempDir())
	if err != nil || len(emptyViolations) != 0 {
		t.Fatalf("expected 0 violations when invariants.json absent, got %+v (err=%v)", emptyViolations, err)
	}
}
