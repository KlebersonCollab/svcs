package bridge_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/bridge"
	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/mcp"
	"github.com/kleber/svcs/internal/store"
)

func TestBackfillGitHistoryAndWhyIntegration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "backfill@svcs.local")
	runGit(t, dir, "config", "user.name", "Backfill Tester")

	// Commit 1: Add CalculateTax and TempHelper.
	writeRepoFile(t, dir, "billing.go", `package billing

func CalculateTax(v float64) float64 {
	return v * 0.1
}

func TempHelper() int {
	return 1
}
`)
	runGit(t, dir, "add", "billing.go")
	runGit(t, dir, "commit", "-m", "feat: add CalculateTax and TempHelper")
	sha1 := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	// Commit 2: Modify CalculateTax.
	writeRepoFile(t, dir, "billing.go", `package billing

func CalculateTax(v float64, rate float64) float64 {
	return v * rate
}

func TempHelper() int {
	return 1
}
`)
	runGit(t, dir, "add", "billing.go")
	runGit(t, dir, "commit", "-m", "feat: parameterize CalculateTax rate")
	sha2 := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	// Commit 3: Non-code commit (README.md only) — should be skipped.
	writeRepoFile(t, dir, "README.md", "# Billing\n")
	runGit(t, dir, "add", "README.md")
	runGit(t, dir, "commit", "-m", "docs: add README")

	// Commit 4: Delete TempHelper.
	writeRepoFile(t, dir, "billing.go", `package billing

func CalculateTax(v float64, rate float64) float64 {
	return v * rate
}
`)
	runGit(t, dir, "add", "billing.go")
	runGit(t, dir, "commit", "-m", "refactor: remove TempHelper")
	sha4 := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	// Init with BackfillHistory enabled.
	initRes, err := bridge.Init(ctx, dir, bridge.InitOptions{
		RequireGit:      true,
		NoHooks:         true,
		BackfillHistory: true,
	})
	if err != nil {
		t.Fatalf("Init error = %v", err)
	}
	if initRes.BackfilledChangeSets != 3 {
		t.Fatalf("BackfilledChangeSets = %d, want 3", initRes.BackfilledChangeSets)
	}

	dbPath := filepath.Join(dir, ".svcs", "svcs.db")
	st, err := store.OpenSQLite(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	// Verify deterministic ChangeSet IDs, ParentIDs, and Intents.
	cs1, err := st.GetChangeSet(ctx, "git-"+sha1)
	if err != nil {
		t.Fatalf("GetChangeSet(sha1) error = %v", err)
	}
	if !strings.HasPrefix(cs1.Intent, "[git "+sha1[:7]+"] feat: add CalculateTax and TempHelper") {
		t.Fatalf("unexpected cs1.Intent: %q", cs1.Intent)
	}
	if cs1.ParentID != "" {
		t.Fatalf("expected empty ParentID for root commit, got %q", cs1.ParentID)
	}

	cs2, err := st.GetChangeSet(ctx, "git-"+sha2)
	if err != nil {
		t.Fatalf("GetChangeSet(sha2) error = %v", err)
	}
	if cs2.ParentID != "git-"+sha1 {
		t.Fatalf("cs2.ParentID = %q, want %q", cs2.ParentID, "git-"+sha1)
	}

	cs4, err := st.GetChangeSet(ctx, "git-"+sha4)
	if err != nil {
		t.Fatalf("GetChangeSet(sha4) error = %v", err)
	}
	var diff4 graph.SemanticDiff
	if err := json.Unmarshal([]byte(cs4.SemanticDiff), &diff4); err != nil {
		t.Fatalf("unmarshal cs4 SemanticDiff: %v", err)
	}
	if len(diff4.Changes) != 1 || diff4.Changes[0].Name != "TempHelper" || diff4.Changes[0].ChangeType != "deleted" {
		t.Fatalf("unexpected cs4 diff: %+v", diff4.Changes)
	}

	// Verify mcp.GraphHistoryProvider.Why returns backfilled ChangeSets.
	hp := mcp.NewGraphHistoryProvider(st, dbPath)
	whyTax, err := hp.Why(ctx, "CalculateTax")
	if err != nil {
		t.Fatalf("Why(CalculateTax) error = %v", err)
	}
	if len(whyTax) != 2 {
		t.Fatalf("Why(CalculateTax) len = %d, want 2: %+v", len(whyTax), whyTax)
	}
	if whyTax[0].ID != "git-"+sha2 || whyTax[1].ID != "git-"+sha1 {
		t.Fatalf("unexpected Why(CalculateTax) order: %q, %q", whyTax[0].ID, whyTax[1].ID)
	}

	whyTemp, err := hp.Why(ctx, "TempHelper")
	if err != nil {
		t.Fatalf("Why(TempHelper) error = %v", err)
	}
	if len(whyTemp) != 2 {
		t.Fatalf("Why(TempHelper) len = %d, want 2", len(whyTemp))
	}
	if whyTemp[0].ID != "git-"+sha4 || whyTemp[1].ID != "git-"+sha1 {
		t.Fatalf("unexpected Why(TempHelper) order: %q, %q", whyTemp[0].ID, whyTemp[1].ID)
	}

	// Verify idempotency: second BackfillGitHistory creates 0 new ChangeSets.
	bf2, err := bridge.BackfillGitHistory(ctx, dir, bridge.BackfillOptions{})
	if err != nil {
		t.Fatalf("second BackfillGitHistory error = %v", err)
	}
	if bf2.CommitsProcessed != 4 || bf2.ChangeSetsCreated != 0 {
		t.Fatalf("second BackfillGitHistory = %+v, want CommitsProcessed=4, ChangeSetsCreated=0", bf2)
	}
}

func TestBackfillLimitAndSkipsSVCSCommits(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	// Add a second commit with SVCS-ChangeSet marker in body (should be skipped).
	writeRepoFile(t, dir, "svcs_gen.go", "package billing\n\nfunc FromSVCS() int { return 1 }\n")
	runGit(t, dir, "add", "svcs_gen.go")
	runGit(t, dir, "commit", "-m", "svcs: generated\n\nSVCS-ChangeSet: cs_existing")

	// Add a third normal commit.
	writeRepoFile(t, dir, "normal.go", "package billing\n\nfunc NormalFn() int { return 2 }\n")
	runGit(t, dir, "add", "normal.go")
	runGit(t, dir, "commit", "-m", "feat: add NormalFn")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true, NoHooks: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	// Limit=2 inspects only the last 2 commits (1 SVCS commit skipped, 1 normal commit created).
	res, err := bridge.BackfillGitHistory(ctx, dir, bridge.BackfillOptions{Limit: 2})
	if err != nil {
		t.Fatalf("BackfillGitHistory(Limit=2) error = %v", err)
	}
	if res.CommitsProcessed != 2 || res.ChangeSetsCreated != 1 {
		t.Fatalf("BackfillGitHistory(Limit=2) = %+v, want CommitsProcessed=2, ChangeSetsCreated=1", res)
	}
}

func TestSyncIngestsExternalGitCommitAndSkipsBackfilledChangeSets(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true, NoHooks: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	// External git commit advancing HEAD.
	writeRepoFile(t, dir, "invoice.go", "package billing\n\nfunc FormatInvoice(id string) string {\n\treturn \"INV-\" + id\n}\n")
	runGit(t, dir, "add", "invoice.go")
	runGit(t, dir, "commit", "-m", "human: add FormatInvoice")
	extSHA := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	res1, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("first Sync error = %v", err)
	}
	if res1.ReindexedFiles != 1 || res1.CommittedChangeSets != 0 {
		t.Fatalf("first Sync = %+v, want ReindexedFiles=1, CommittedChangeSets=0", res1)
	}

	dbPath := filepath.Join(dir, ".svcs", "svcs.db")
	st, err := store.OpenSQLite(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	hp := mcp.NewGraphHistoryProvider(st, dbPath)
	why, err := hp.Why(ctx, "FormatInvoice")
	_ = st.Close()
	if err != nil {
		t.Fatalf("Why(FormatInvoice) error = %v", err)
	}
	if len(why) != 1 || why[0].ID != "git-"+extSHA {
		t.Fatalf("expected backfilled ChangeSet git-%s in Why(FormatInvoice), got %+v", extSHA, why)
	}

	// Subsequent Sync must NOT fail with ErrUnverifiedSync or re-commit git-* ChangeSets.
	res2, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("second Sync error = %v", err)
	}
	if res2.CommittedChangeSets != 0 || res2.ReindexedFiles != 0 {
		t.Fatalf("second Sync = %+v, want 0 committed and 0 reindexed", res2)
	}
}
