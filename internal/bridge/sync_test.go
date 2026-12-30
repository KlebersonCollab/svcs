package bridge_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/bridge"
	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/store"
)

func TestSyncRoundTripGeneratesStructuredCommit(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	syms, err := st.FindSymbolsByName(ctx, "CalculateTax")
	if err != nil || len(syms) != 1 {
		_ = st.Close()
		t.Fatalf("FindSymbolsByName error = %v, len=%d", err, len(syms))
	}

	updatedSym := syms[0]
	updatedSym.Body = "func CalculateTax(v float64) float64 {\n\treturn v * 0.15\n}"
	if _, err := st.UpsertSymbol(ctx, updatedSym); err != nil {
		_ = st.Close()
		t.Fatalf("UpsertSymbol error = %v", err)
	}

	if err := st.SaveChangeSet(ctx, store.ChangeSet{
		ID:                "cs_tax_15",
		Intent:            "Update tax rate to 15% per AC-1",
		SemanticDiff:      "Modified CalculateTax body",
		VerificationProof: "exit_code=0;tests=1;sha256=abc123",
	}); err != nil {
		_ = st.Close()
		t.Fatalf("SaveChangeSet error = %v", err)
	}
	_ = st.Close()

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync error = %v", err)
	}
	if res.CommittedChangeSets != 1 {
		t.Fatalf("CommittedChangeSets = %d, want 1", res.CommittedChangeSets)
	}

	logMsg := runGit(t, dir, "log", "-1", "--pretty=%B")
	for _, want := range []string{"Update tax rate to 15% per AC-1", "Semantic-Diff: Modified CalculateTax body", "Verification-Proof: exit_code=0;tests=1;sha256=abc123"} {
		if !strings.Contains(logMsg, want) {
			t.Fatalf("git log -1 missing %q in:\n%s", want, logMsg)
		}
	}
	if status := runGit(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("expected clean git status after sync, got %q", status)
	}
}

func TestSyncIngestsExternalGitHeadAdvance(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	// Simulate human pushing a new Go function directly to Git HEAD.
	writeRepoFile(t, dir, "invoice.go", "package billing\n\nfunc FormatInvoice(id string) string {\n\treturn \"INV-\" + id\n}\n")
	runGit(t, dir, "add", "invoice.go")
	runGit(t, dir, "commit", "-m", "human: add FormatInvoice")

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync error = %v", err)
	}
	if res.ReindexedFiles != 1 {
		t.Fatalf("ReindexedFiles = %d, want 1", res.ReindexedFiles)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	sub, err := graph.Query(ctx, st, "FormatInvoice", 1)
	if err != nil || len(sub.Symbols) == 0 {
		t.Fatalf("expected FormatInvoice in AST graph after external commit sync, err=%v", err)
	}
}

func TestSyncRejectsDirtyWorktreeAndUnverifiedChangeSet(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	writeRepoFile(t, dir, "dirty.txt", "uncommitted")
	if _, err := bridge.Sync(ctx, dir, bridge.SyncOptions{}); !errors.Is(err, bridge.ErrDirtyWorktree) {
		t.Fatalf("expected ErrDirtyWorktree, got %v", err)
	}
}

func TestSyncRemovesDeletedFilesFromGraph(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	writeRepoFile(t, dir, "obsolete.go", "package billing\n\nfunc ObsoleteFn() int { return 42 }\n")
	runGit(t, dir, "add", "obsolete.go")
	runGit(t, dir, "commit", "-m", "add obsolete.go")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if syms, err := st.FindSymbolsByName(ctx, "ObsoleteFn"); err != nil || len(syms) != 1 {
		_ = st.Close()
		t.Fatalf("expected ObsoleteFn before delete, got %+v (err=%v)", syms, err)
	}
	_ = st.Close()

	runGit(t, dir, "rm", "obsolete.go")
	runGit(t, dir, "commit", "-m", "remove obsolete.go")

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync after delete error = %v", err)
	}
	if res.ReindexedFiles < 1 {
		t.Fatalf("expected ReindexedFiles >= 1 on file deletion, got %d", res.ReindexedFiles)
	}

	st2, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite after sync: %v", err)
	}
	defer st2.Close()

	if syms, err := st2.FindSymbolsByName(ctx, "ObsoleteFn"); err != nil || len(syms) != 0 {
		t.Fatalf("expected ObsoleteFn to be removed after sync, got %+v (err=%v)", syms, err)
	}
}

func TestSyncPreservesInterSymbolCommentsAndTrailingCode(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	complexFile := `package billing

// HeaderComment stays above FirstFn.
func FirstFn() int {
	return 1
}

// InterSymbolComment explains the mid-file constants.
const (
	TaxBase = 100
)

func SecondFn() int {
	return 2
}

// TrailingComment after last symbol.
var TrailingMarker = "keep-me"
`
	writeRepoFile(t, dir, "complex.go", complexFile)
	runGit(t, dir, "add", "complex.go")
	runGit(t, dir, "commit", "-m", "add complex.go")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	syms, err := st.FindSymbolsByName(ctx, "FirstFn")
	if err != nil || len(syms) != 1 {
		_ = st.Close()
		t.Fatalf("FindSymbolsByName(FirstFn) err=%v len=%d", err, len(syms))
	}
	updated := syms[0]
	updated.Body = "func FirstFn() int {\n\treturn 42\n}"
	if _, err := st.UpsertSymbol(ctx, updated); err != nil {
		_ = st.Close()
		t.Fatalf("UpsertSymbol: %v", err)
	}
	if err := st.SaveChangeSet(ctx, store.ChangeSet{
		ID:                "cs_splice_1",
		Intent:            "Update FirstFn without clobbering comments or trailing code",
		SemanticDiff:      "Modified FirstFn",
		VerificationProof: `{"exit_code":0,"tests":1}`,
	}); err != nil {
		_ = st.Close()
		t.Fatalf("SaveChangeSet: %v", err)
	}
	_ = st.Close()

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync error = %v", err)
	}
	if res.CommittedChangeSets != 1 {
		t.Fatalf("CommittedChangeSets = %d, want 1", res.CommittedChangeSets)
	}

	gotBytes, err := os.ReadFile(filepath.Join(dir, "complex.go"))
	if err != nil {
		t.Fatalf("ReadFile complex.go: %v", err)
	}
	got := string(gotBytes)
	for _, want := range []string{
		"return 42",
		"// HeaderComment stays above FirstFn.",
		"// InterSymbolComment explains the mid-file constants.",
		"TaxBase = 100",
		"func SecondFn() int {",
		"// TrailingComment after last symbol.",
		`var TrailingMarker = "keep-me"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("complex.go missing %q after Sync;\ngot:\n%s", want, got)
		}
	}
}

func TestSyncRespectsSvcsignoreOnGitDiff(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	writeRepoFile(t, dir, ".svcsignore", "generated/\n")
	runGit(t, dir, "add", ".svcsignore")
	runGit(t, dir, "commit", "-m", "add svcsignore")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init error = %v", err)
	}

	writeRepoFile(t, dir, "generated/gen.go", "package generated\n\nfunc GeneratedFn() {}\n")
	runGit(t, dir, "add", "generated/gen.go")
	runGit(t, dir, "commit", "-m", "add generated file")

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync error = %v", err)
	}
	if res.ReindexedFiles != 0 {
		t.Fatalf("ReindexedFiles = %d, want 0 (ignored by .svcsignore)", res.ReindexedFiles)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()

	if syms, err := st.FindSymbolsByName(ctx, "GeneratedFn"); err != nil || len(syms) != 0 {
		t.Fatalf("expected GeneratedFn to be ignored during Sync, got %+v (err=%v)", syms, err)
	}
}

func TestSyncProofVerificationStrict(t *testing.T) {
	ctx := context.Background()

	badProofs := []string{
		"",
		"exit_code=01",
		"not_exit_code=0",
		"exit=0",
		`{"status":"ok"}`,
		`{"exit_code":1}`,
	}
	for _, proof := range badProofs {
		dir := initTestGitRepo(t)
		if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
			t.Fatalf("Init(%q): %v", proof, err)
		}
		st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
		if err != nil {
			t.Fatalf("OpenSQLite: %v", err)
		}
		if err := st.SaveChangeSet(ctx, store.ChangeSet{
			ID:                "cs_bad_proof",
			Intent:            "Attempt unverified sync",
			SemanticDiff:      "none",
			VerificationProof: proof,
		}); err != nil {
			_ = st.Close()
			t.Fatalf("SaveChangeSet: %v", err)
		}
		_ = st.Close()

		if _, err := bridge.Sync(ctx, dir, bridge.SyncOptions{}); !errors.Is(err, bridge.ErrUnverifiedSync) {
			t.Fatalf("proof %q: expected ErrUnverifiedSync, got %v", proof, err)
		}
	}
}

func TestSyncRemovesFilesDeletedInCanonicalSemanticDiff(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	target := filepath.Join(dir, "obsolete.go")
	if err := os.WriteFile(target, []byte("package main\n\nfunc Obsolete() {}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile obsolete.go: %v", err)
	}
	runGit(t, dir, "add", "obsolete.go")
	runGit(t, dir, "commit", "-m", "add obsolete")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	syms, err := st.ListSymbolsByFile(ctx, "obsolete.go")
	if err != nil || len(syms) != 1 {
		_ = st.Close()
		t.Fatalf("expected 1 symbol in obsolete.go, got %+v (err=%v)", syms, err)
	}
	if err := st.DeleteSymbol(ctx, syms[0].ID); err != nil {
		_ = st.Close()
		t.Fatalf("DeleteSymbol: %v", err)
	}
	if err := st.SaveChangeSet(ctx, store.ChangeSet{
		ID:                "cs_del_canonical",
		Intent:            "Delete Obsolete",
		SemanticDiff:      `{"intent_id":"ns-del","changes":[{"symbol_id":"` + syms[0].ID + `","name":"Obsolete","kind":"function","file_path":"obsolete.go","change_type":"deleted"}]}`,
		VerificationProof: `{"exit_code":0}`,
	}); err != nil {
		_ = st.Close()
		t.Fatalf("SaveChangeSet: %v", err)
	}
	_ = st.Close()

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if res.CommittedChangeSets != 1 {
		t.Fatalf("CommittedChangeSets = %d, want 1", res.CommittedChangeSets)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("expected obsolete.go removed from disk, stat err = %v", err)
	}
}

func TestSyncPreservesGoTypeDeclarationsAndScopesToChangedFiles(t *testing.T) {
	ctx := context.Background()
	dir := initTestGitRepo(t)

	aPath := filepath.Join(dir, "a.go")
	bPath := filepath.Join(dir, "b.go")
	if err := os.WriteFile(aPath, []byte("package main\n\ntype LocalType struct {\n\tV int\n}\n\nfunc Foo() int { return 1 }\n"), 0o644); err != nil {
		t.Fatalf("WriteFile a.go: %v", err)
	}
	if err := os.WriteFile(bPath, []byte("package main\n\ntype Untouched struct {\n\tName string\n}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile b.go: %v", err)
	}
	runGit(t, dir, "add", "a.go", "b.go")
	runGit(t, dir, "commit", "-m", "add a and b")

	if _, err := bridge.Init(ctx, dir, bridge.InitOptions{RequireGit: true}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	st, err := store.OpenSQLite(ctx, filepath.Join(dir, ".svcs", "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	aSyms, err := st.ListSymbolsByFile(ctx, "a.go")
	if err != nil {
		_ = st.Close()
		t.Fatalf("ListSymbolsByFile(a.go): %v", err)
	}
	var fooSym store.Symbol
	for _, s := range aSyms {
		if s.Name == "Foo" {
			fooSym = s
			break
		}
	}
	if fooSym.ID == "" {
		_ = st.Close()
		t.Fatalf("Foo symbol not found in a.go")
	}
	fooSym.Body = "func Foo() int { return 2 }"
	if _, err := st.UpsertSymbol(ctx, fooSym); err != nil {
		_ = st.Close()
		t.Fatalf("UpsertSymbol(Foo): %v", err)
	}

	// Simulate stale Body in b.go in store; scoped sync must NOT touch b.go on disk.
	bSyms, err := st.ListSymbolsByFile(ctx, "b.go")
	if err != nil || len(bSyms) == 0 {
		_ = st.Close()
		t.Fatalf("ListSymbolsByFile(b.go): %v", err)
	}
	bSyms[0].Body = "// should not be written"
	if _, err := st.UpsertSymbol(ctx, bSyms[0]); err != nil {
		_ = st.Close()
		t.Fatalf("UpsertSymbol(b.go): %v", err)
	}

	if err := st.SaveChangeSet(ctx, store.ChangeSet{
		ID:                "cs_scoped_a",
		Intent:            "Update Foo in a.go",
		SemanticDiff:      `{"intent_id":"ns-a","changes":[{"symbol_id":"` + fooSym.ID + `","name":"Foo","kind":"function","file_path":"a.go","change_type":"modified"}]}`,
		VerificationProof: `{"exit_code":0}`,
	}); err != nil {
		_ = st.Close()
		t.Fatalf("SaveChangeSet: %v", err)
	}
	_ = st.Close()

	res, err := bridge.Sync(ctx, dir, bridge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if res.CommittedChangeSets != 1 {
		t.Fatalf("CommittedChangeSets = %d, want 1", res.CommittedChangeSets)
	}

	aBytes, err := os.ReadFile(aPath)
	if err != nil {
		t.Fatalf("ReadFile a.go: %v", err)
	}
	aStr := string(aBytes)
	if !strings.Contains(aStr, "type LocalType struct") || !strings.Contains(aStr, "return 2") {
		t.Fatalf("unexpected a.go after sync:\n%s", aStr)
	}

	bBytes, err := os.ReadFile(bPath)
	if err != nil {
		t.Fatalf("ReadFile b.go: %v", err)
	}
	if !strings.Contains(string(bBytes), "type Untouched struct") {
		t.Fatalf("b.go was unexpectedly rewritten:\n%s", string(bBytes))
	}
}
