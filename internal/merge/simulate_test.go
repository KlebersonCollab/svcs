package merge_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/merge"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

func setupMergeEnv(t *testing.T) (context.Context, *store.SQLiteStore, *namespace.Manager) {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "svcs.db")

	st, err := store.OpenSQLite(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	mgr, err := namespace.OpenManager(ctx, dbPath, st)
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	return ctx, st, mgr
}

func seedServiceFile(t *testing.T, ctx context.Context, st store.Store) (validateSym, formatSym store.Symbol) {
	t.Helper()
	src := []byte(`package service

func ValidateOrder(id string) error {
	if id == "" {
		return nil
	}
	return nil
}

func FormatInvoice(id string) string {
	return "INV-" + id
}
`)
	syms, err := graph.IndexFile(ctx, st, "service.go", src)
	if err != nil {
		t.Fatalf("IndexFile: %v", err)
	}
	for _, s := range syms {
		switch s.Name {
		case "ValidateOrder":
			validateSym = s
		case "FormatInvoice":
			formatSym = s
		}
	}
	return validateSym, formatSym
}

func TestSimulateDisjointSameFileMerge(t *testing.T) {
	ctx, st, mgr := setupMergeEnv(t)
	validateSym, formatSym := seedServiceFile(t, ctx, st)

	if _, err := mgr.Fork(ctx, "ns-a", "cs_base"); err != nil {
		t.Fatalf("Fork A: %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-b", "cs_base"); err != nil {
		t.Fatalf("Fork B: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-a", validateSym.ID, `func ValidateOrder(id string) error {
	if len(id) == 0 {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol A: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-b", formatSym.ID, `func FormatInvoice(id string) string {
	return "INVOICE-" + id
}`); err != nil {
		t.Fatalf("PatchSymbol B: %v", err)
	}

	res, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b")
	if err != nil {
		t.Fatalf("Simulate: %v", err)
	}
	if res.Conflict {
		t.Fatalf("expected Conflict=false, got true (collisions=%+v, contracts=%+v)", res.SymbolCollisions, res.ContractConflicts)
	}
	if len(res.CombinedSymbols) != 2 {
		t.Fatalf("expected 2 combined symbols, got %d", len(res.CombinedSymbols))
	}
}

func TestSimulateSameSymbolCollision(t *testing.T) {
	ctx, st, mgr := setupMergeEnv(t)
	validateSym, _ := seedServiceFile(t, ctx, st)

	if _, err := mgr.Fork(ctx, "ns-a", "cs_base"); err != nil {
		t.Fatalf("Fork A: %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-b", "cs_base"); err != nil {
		t.Fatalf("Fork B: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-a", validateSym.ID, `func ValidateOrder(id string) error {
	if id == "bad" {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol A: %v", err)
	}

	if _, err := mgr.PatchSymbol(ctx, "ns-b", validateSym.ID, `func ValidateOrder(id string) error {
	if id == "invalid" {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol B: %v", err)
	}

	res, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b")
	if !errors.Is(err, merge.ErrSymbolCollision) {
		t.Fatalf("Simulate error = %v, want ErrSymbolCollision", err)
	}
	if !res.Conflict || len(res.SymbolCollisions) != 1 {
		t.Fatalf("expected 1 symbol collision, got res=%+v", res)
	}
}

func TestSimulateContractConflictDetection(t *testing.T) {
	ctx, st, mgr := setupMergeEnv(t)
	validateSym, _ := seedServiceFile(t, ctx, st)

	if _, err := mgr.Fork(ctx, "ns-a", "cs_base"); err != nil {
		t.Fatalf("Fork A: %v", err)
	}
	if _, err := mgr.Fork(ctx, "ns-b", "cs_base"); err != nil {
		t.Fatalf("Fork B: %v", err)
	}

	// Namespace A changes ValidateOrder signature from 1 param to 2 params.
	if _, err := mgr.PatchSymbol(ctx, "ns-a", validateSym.ID, `func ValidateOrder(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	return nil
}`); err != nil {
		t.Fatalf("PatchSymbol A: %v", err)
	}

	// Namespace B adds a new caller Checkout() calling ValidateOrder("123") with the old 1-arg signature.
	if _, err := mgr.AddSymbol(ctx, "ns-b", "checkout.go", `func Checkout() error {
	return ValidateOrder("123")
}`); err != nil {
		t.Fatalf("AddSymbol B: %v", err)
	}

	res, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b")
	if !errors.Is(err, merge.ErrContractConflict) {
		t.Fatalf("Simulate error = %v, want ErrContractConflict", err)
	}
	if !res.Conflict || len(res.ContractConflicts) == 0 {
		t.Fatalf("expected ContractConflicts, got %+v", res)
	}
	cc := res.ContractConflicts[0]
	if cc.CallerName != "Checkout" || cc.CalleeName != "ValidateOrder" {
		t.Fatalf("unexpected ContractConflict details: %+v", cc)
	}

	// If Namespace B updates Checkout() to pass 2 args matching the new signature, merge succeeds.
	if _, err := mgr.Fork(ctx, "ns-b-fixed", "cs_base"); err != nil {
		t.Fatalf("Fork B-fixed: %v", err)
	}
	if _, err := mgr.AddSymbol(ctx, "ns-b-fixed", "checkout.go", `func Checkout(ctx context.Context) error {
	return ValidateOrder(ctx, "123")
}`); err != nil {
		t.Fatalf("AddSymbol B-fixed: %v", err)
	}

	resOK, err := merge.Simulate(ctx, mgr, "ns-a", "ns-b-fixed")
	if err != nil {
		t.Fatalf("Simulate fixed: %v", err)
	}
	if resOK.Conflict {
		t.Fatalf("expected Conflict=false when caller matches new signature, got %+v", resOK)
	}
}

func TestCheckCallerContractPythonSelfAndNonCallable(t *testing.T) {
	// Python method with leading `self` should expect 1 arg when called as `svc.compute(10)`.
	pyCaller := store.Symbol{
		ID:       "sym_py_caller",
		Name:     "run",
		Language: "python",
		Body:     "def run(svc):\n    return svc.compute(10)\n",
	}
	pyCalleeOK := store.Symbol{
		ID:        "sym_py_callee",
		Name:      "compute",
		Language:  "python",
		Signature: "def compute(self, x: int) -> int:",
	}
	if conflict := merge.CheckCallerContract(pyCaller, "def compute(self, x):", pyCalleeOK); conflict != nil {
		t.Fatalf("expected no conflict for Python self method with matching arg count, got %+v", conflict)
	}

	// Changing to 2 non-self args must trigger a ContractConflict.
	pyCalleeBad := store.Symbol{
		ID:        "sym_py_callee",
		Name:      "compute",
		Language:  "python",
		Signature: "def compute(self, x: int, y: int) -> int:",
	}
	if conflict := merge.CheckCallerContract(pyCaller, "def compute(self, x):", pyCalleeBad); conflict == nil {
		t.Fatalf("expected ContractConflict when Python call passes 1 arg but method expects 2 (excluding self)")
	}

	// Python classmethod with leading `cls`.
	pyClsCaller := store.Symbol{
		ID:       "sym_py_cls_caller",
		Name:     "make",
		Language: "python",
		Body:     "def make():\n    return Factory.build('a', 'b')\n",
	}
	pyClsCallee := store.Symbol{
		ID:        "sym_py_cls_callee",
		Name:      "build",
		Language:  "python",
		Signature: "def build(cls, a: str, b: str):",
	}
	if conflict := merge.CheckCallerContract(pyClsCaller, "def build(cls, a, b):", pyClsCallee); conflict != nil {
		t.Fatalf("expected no conflict for Python cls method, got %+v", conflict)
	}

	// Non-callable symbol (struct/interface/table without `(` in signature) must not produce spurious conflict.
	structCaller := store.Symbol{
		ID:       "sym_go_caller",
		Name:     "Handle",
		Language: "go",
		Body:     "func Handle(u User) string { return u.Name }",
	}
	structCallee := store.Symbol{
		ID:        "sym_go_user",
		Name:      "User",
		Kind:      "struct",
		Language:  "go",
		Signature: "type User struct { Name string; Age int }",
	}
	if conflict := merge.CheckCallerContract(structCaller, "type User struct { Name string }", structCallee); conflict != nil {
		t.Fatalf("expected nil conflict for non-callable struct signature change, got %+v", conflict)
	}
}

func TestCheckCallerContractPolyglotJSTSRust(t *testing.T) {
	cases := []struct {
		name         string
		lang         string
		callerBody   string
		oldSig       string
		newSigOK     string
		newSigBad    string
		calleeName   string
	}{
		{
			name:       "javascript",
			lang:       "javascript",
			callerBody: "function checkout(id) { return calcTotal(id, 1); }",
			oldSig:     "function calcTotal(id)",
			newSigOK:   "function calcTotal(id, qty)",
			newSigBad:  "function calcTotal(id, qty, discount)",
			calleeName: "calcTotal",
		},
		{
			name:       "typescript",
			lang:       "typescript",
			callerBody: "export function checkout(id: string): number { return calcTotal(id, 2); }",
			oldSig:     "function calcTotal(id: string): number",
			newSigOK:   "export function calcTotal(id: string, qty: number): number",
			newSigBad:  "export function calcTotal(id: string): number",
			calleeName: "calcTotal",
		},
		{
			name:       "rust",
			lang:       "rust",
			callerBody: "fn checkout(id: &str) -> i32 { calc_total(id, 3) }",
			oldSig:     "fn calc_total(id: &str) -> i32",
			newSigOK:   "pub fn calc_total(id: &str, qty: i32) -> i32",
			newSigBad:  "pub fn calc_total(id: &str, qty: i32, tax: i32) -> i32",
			calleeName: "calc_total",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			caller := store.Symbol{
				ID:       "sym_caller_" + tc.name,
				Name:     "checkout",
				Language: tc.lang,
				Body:     tc.callerBody,
			}
			calleeOK := store.Symbol{
				ID:        "sym_callee_" + tc.name,
				Name:      tc.calleeName,
				Language:  tc.lang,
				Signature: tc.newSigOK,
			}
			if conflict := merge.CheckCallerContract(caller, tc.oldSig, calleeOK); conflict != nil {
				t.Fatalf("expected nil conflict for matching %s call-site, got %+v", tc.name, conflict)
			}

			calleeBad := store.Symbol{
				ID:        "sym_callee_" + tc.name,
				Name:      tc.calleeName,
				Language:  tc.lang,
				Signature: tc.newSigBad,
			}
			if conflict := merge.CheckCallerContract(caller, tc.oldSig, calleeBad); conflict == nil {
				t.Fatalf("expected ContractConflict for mismatched %s call-site", tc.name)
			}
		})
	}
}

func TestCheckCallerContractVariadicDefaultAndTypes(t *testing.T) {
	// 1. Go variadic parameter allows 1+ arguments without false positive.
	goCaller := store.Symbol{
		ID:       "sym_go_caller",
		Name:     "Run",
		Language: "go",
		Body:     "package p\nfunc Run() { Log(\"ok\", 1, 2) }",
	}
	goCallee := store.Symbol{
		ID:        "sym_go_log",
		Name:      "Log",
		Language:  "go",
		Signature: "func Log(msg string, args ...any)",
	}
	if conflict := merge.CheckCallerContract(goCaller, "func Log(msg string)", goCallee); conflict != nil {
		t.Fatalf("expected nil conflict for Go variadic call, got %+v", conflict)
	}

	// 2. Python default parameter allows omitting optional arg.
	pyCaller := store.Symbol{
		ID:       "sym_py_caller",
		Name:     "run",
		Language: "python",
		Body:     "def run():\n    return greet('ada')\n",
	}
	pyCallee := store.Symbol{
		ID:        "sym_py_greet",
		Name:      "greet",
		Language:  "python",
		Signature: "def greet(name, prefix='hi')",
	}
	if conflict := merge.CheckCallerContract(pyCaller, "def greet(name)", pyCallee); conflict != nil {
		t.Fatalf("expected nil conflict for Python default param, got %+v", conflict)
	}

	// 3. Same arity but changed parameter type in Go triggers ContractConflict.
	goTypeCaller := store.Symbol{
		ID:       "sym_go_type_caller",
		Name:     "Run",
		Language: "go",
		Body:     "package p\nfunc Run() int { return Calc(10) }",
	}
	goTypeCallee := store.Symbol{
		ID:        "sym_go_calc",
		Name:      "Calc",
		Language:  "go",
		Signature: "func Calc(x string) int",
	}
	if conflict := merge.CheckCallerContract(goTypeCaller, "func Calc(x int) int", goTypeCallee); conflict == nil {
		t.Fatalf("expected ContractConflict when Go parameter type changes from int to string")
	}
}
