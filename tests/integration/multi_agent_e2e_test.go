package integration_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/bridge"
	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/merge"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestMultiAgentEndToEndWorkflow(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	runGitCmd(t, dir, "init")
	runGitCmd(t, dir, "config", "user.email", "e2e@svcs.local")
	runGitCmd(t, dir, "config", "user.name", "SVCS E2E")

	serviceSrc := `package service

func ValidateOrder(id string) error {
	return nil
}

func FormatInvoice(id string) string {
	return "INV-" + id
}
`
	if err := os.WriteFile(filepath.Join(dir, "service.go"), []byte(serviceSrc), 0o644); err != nil {
		t.Fatalf("write service.go: %v", err)
	}
	runGitCmd(t, dir, "add", ".")
	runGitCmd(t, dir, "commit", "-m", "init service")

	// 1. Ingest Git repo into SVCS.
	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("bridge.Init error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()
	mgr, err := namespace.OpenManager(ctx, filepath.Join(dir, ".svcs", "namespaces.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	defer mgr.Close()

	valSyms, _ := st.FindSymbolsByName(ctx, "ValidateOrder")
	fmtSyms, _ := st.FindSymbolsByName(ctx, "FormatInvoice")
	if len(valSyms) != 1 || len(fmtSyms) != 1 {
		_ = mgr.Close()
		_ = st.Close()
		t.Fatalf("expected ValidateOrder and FormatInvoice in store")
	}

	// 2. Parallel disjoint same-file edits in two CoW Intent Namespaces.
	if _, err := mgr.Fork(ctx, "agent-a", "HEAD"); err != nil {
		t.Fatalf("Fork agent-a: %v", err)
	}
	if _, err := mgr.Fork(ctx, "agent-b", "HEAD"); err != nil {
		t.Fatalf("Fork agent-b: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "agent-a", valSyms[0].ID, "func ValidateOrder(id string) error {\n\tif id == \"\" {\n\t\treturn nil\n\t}\n\treturn nil\n}"); err != nil {
		t.Fatalf("PatchSymbol agent-a: %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "agent-b", fmtSyms[0].ID, "func FormatInvoice(id string) string {\n\treturn \"INVOICE-\" + id\n}"); err != nil {
		t.Fatalf("PatchSymbol agent-b: %v", err)
	}

	simOK, err := merge.Simulate(ctx, mgr, "agent-a", "agent-b")
	if err != nil {
		t.Fatalf("merge.Simulate(agent-a, agent-b) error = %v", err)
	}
	if simOK.Conflict {
		t.Fatalf("expected clean disjoint merge, got conflicts: %+v", simOK)
	}

	// 3. Contract Conflict detection when signature changes vs stale caller.
	if _, err := mgr.Fork(ctx, "agent-sig", "HEAD"); err != nil {
		t.Fatalf("Fork agent-sig: %v", err)
	}
	if _, err := mgr.Fork(ctx, "agent-call", "HEAD"); err != nil {
		t.Fatalf("Fork agent-call: %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "agent-sig", valSyms[0].ID, "func ValidateOrder(ctx string, id string) error {\n\treturn nil\n}"); err != nil {
		t.Fatalf("PatchSymbol agent-sig: %v", err)
	}
	if _, err := mgr.AddSymbol(ctx, "agent-call", "checkout.go", "func Checkout() {\n\t_ = ValidateOrder(\"123\")\n}"); err != nil {
		t.Fatalf("AddSymbol agent-call: %v", err)
	}

	simConflict, err := merge.Simulate(ctx, mgr, "agent-sig", "agent-call")
	if !errors.Is(err, merge.ErrContractConflict) {
		t.Fatalf("expected ErrContractConflict, got %v", err)
	}
	if !simConflict.Conflict || len(simConflict.ContractConflicts) == 0 {
		t.Fatalf("expected ContractConflict details, got %+v", simConflict)
	}

	// 4. Apply verified patch to store, build structured ChangeSet, and svcs sync to Git.
	updatedFmt := fmtSyms[0]
	updatedFmt.Body = "func FormatInvoice(id string) string {\n\treturn \"INVOICE-\" + id\n}"
	updatedFmt.ContentHash = "hash_fmt_v2"
	if _, err := st.UpsertSymbol(ctx, updatedFmt); err != nil {
		t.Fatalf("UpsertSymbol: %v", err)
	}
	cs, err := graph.BuildChangeSet(ctx, mgr, "agent-b", graph.ChangeSetOptions{
		Intent:            "Standardize invoice prefix",
		VerificationProof: "exit_code=0;sha256=e2e",
	})
	if err != nil {
		t.Fatalf("BuildChangeSet: %v", err)
	}
	if err := st.SaveChangeSet(ctx, cs); err != nil {
		t.Fatalf("SaveChangeSet: %v", err)
	}

	_ = mgr.Close()
	_ = st.Close()

	syncRes, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("bridge.Sync error = %v", err)
	}
	if syncRes.CommittedChangeSets != 1 {
		t.Fatalf("CommittedChangeSets = %d, want 1", syncRes.CommittedChangeSets)
	}
	logOut := runGitCmd(t, dir, "log", "-1", "--pretty=%B")
	if !strings.Contains(logOut, "Standardize invoice prefix") || !strings.Contains(logOut, "Verification-Proof: exit_code=0;sha256=e2e") {
		t.Fatalf("unexpected git commit message:\n%s", logOut)
	}
}
