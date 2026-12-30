package ui_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
	"github.com/kleber/svcs/internal/ui"
)

func TestCockpitUIAndEndpoints(t *testing.T) {
	ctx := context.Background()
	dataDir := filepath.Join(t.TempDir(), ".svcs")

	st, err := store.OpenSQLite(ctx, filepath.Join(dataDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	sym, err := st.UpsertSymbol(ctx, store.Symbol{
		Name:        "CalculateTax",
		Kind:        "function",
		Language:    "go",
		FilePath:    "billing.go",
		Signature:   "func CalculateTax(v float64) float64",
		ContentHash: "hash_1",
		Body:        "func CalculateTax(v float64) float64 { return v * 0.1 }",
	})
	if err != nil {
		t.Fatalf("UpsertSymbol error = %v", err)
	}
	if err := st.SaveChangeSet(ctx, store.ChangeSet{
		ID:                "cs_ui_1",
		Intent:            "Initial tax calculation",
		SemanticDiff:      "Added CalculateTax",
		VerificationProof: "exit_code=0;sha256=abc",
	}); err != nil {
		t.Fatalf("SaveChangeSet error = %v", err)
	}

	mgr, err := namespace.OpenManager(ctx, filepath.Join(dataDir, "namespaces.db"), st)
	if err != nil {
		t.Fatalf("OpenManager error = %v", err)
	}
	defer mgr.Close()

	if _, err := mgr.Fork(ctx, "feat-tax", "cs_ui_1"); err != nil {
		t.Fatalf("Fork error = %v", err)
	}
	if _, err := mgr.PatchSymbol(ctx, "feat-tax", sym.ID, "func CalculateTax(v float64) float64 { return v * 0.2 }"); err != nil {
		t.Fatalf("PatchSymbol error = %v", err)
	}

	handler := ui.NewHandler(dataDir, st, mgr)

	// 1. GET / serves embedded HTML.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SVCS Cockpit") {
		t.Fatalf("GET / = %d, body=%q", rec.Code, rec.Body.String()[:min(120, len(rec.Body.String()))])
	}

	// 2. GET /api/status returns counts and MCP tool list.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/status = %d", rec.Code)
	}
	var status struct {
		SymbolCount    int      `json:"symbol_count"`
		NamespaceCount int      `json:"namespace_count"`
		ChangeSetCount int      `json:"changeset_count"`
		MCPTools       []string `json:"mcp_tools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if status.SymbolCount != 1 || status.NamespaceCount != 1 || status.ChangeSetCount != 1 || len(status.MCPTools) < 5 {
		t.Fatalf("unexpected status: %+v", status)
	}

	// 3. GET /api/graph, /api/namespaces, /api/changesets.
	for _, ep := range []string{"/api/graph", "/api/namespaces", "/api/changesets"} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", ep, rec.Code)
		}
	}
}

func TestCockpitConfigGetPostAndValidation(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), ".svcs")
	handler := ui.NewHandler(dataDir, nil, nil)

	// Default config when missing.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/config = %d", rec.Code)
	}

	// Invalid timeout rejected (BR-2).
	badBody := bytes.NewBufferString(`{"verification_timeout_seconds": 0}`)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/config", badBody))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid timeout, got %d", rec.Code)
	}

	// Valid config persisted.
	goodBody := bytes.NewBufferString(`{"go_test_cmd":"go test ./...","python_test_cmd":"pytest","verification_timeout_seconds":45,"mcp_http_addr":"127.0.0.1:7431"}`)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/config", goodBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/config = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if !strings.Contains(rec.Body.String(), `"verification_timeout_seconds":45`) {
		t.Fatalf("expected persisted timeout 45, got %s", rec.Body.String())
	}
}

func TestCockpitGraphSymbolLimitAbove500(t *testing.T) {
	ctx := context.Background()
	dataDir := filepath.Join(t.TempDir(), ".svcs")

	st, err := store.OpenSQLite(ctx, filepath.Join(dataDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	const totalSymbols = 550
	for i := 0; i < totalSymbols; i++ {
		if _, err := st.UpsertSymbol(ctx, store.Symbol{
			Name:        fmt.Sprintf("Func%04d", i),
			Kind:        "function",
			Language:    "go",
			FilePath:    fmt.Sprintf("pkg/file_%04d.go", i),
			Signature:   fmt.Sprintf("func Func%04d()", i),
			ContentHash: fmt.Sprintf("hash_%04d", i),
			Body:        fmt.Sprintf("func Func%04d() {}", i),
			StartLine:   1,
			EndLine:     1,
		}); err != nil {
			t.Fatalf("UpsertSymbol(%d) error = %v", i, err)
		}
	}

	handler := ui.NewHandler(dataDir, st, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graph", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph = %d", rec.Code)
	}

	var resp struct {
		Symbols []store.Symbol `json:"symbols"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal /api/graph: %v", err)
	}
	if len(resp.Symbols) != totalSymbols {
		t.Fatalf("expected %d symbols from /api/graph, got %d", totalSymbols, len(resp.Symbols))
	}
}

func TestCockpitGraphReturnsEdges(t *testing.T) {
	ctx := context.Background()
	dataDir := filepath.Join(t.TempDir(), ".svcs")

	st, err := store.OpenSQLite(ctx, filepath.Join(dataDir, "svcs.db"))
	if err != nil {
		t.Fatalf("OpenSQLite error = %v", err)
	}
	defer st.Close()

	s1, err := st.UpsertSymbol(ctx, store.Symbol{
		Name: "Caller", Kind: "function", Language: "go", FilePath: "a.go",
		Signature: "func Caller()", ContentHash: "h1", Body: "func Caller() { Callee() }", StartLine: 1, EndLine: 1,
	})
	if err != nil {
		t.Fatalf("UpsertSymbol s1: %v", err)
	}
	s2, err := st.UpsertSymbol(ctx, store.Symbol{
		Name: "Callee", Kind: "function", Language: "go", FilePath: "a.go",
		Signature: "func Callee()", ContentHash: "h2", Body: "func Callee() {}", StartLine: 2, EndLine: 2,
	})
	if err != nil {
		t.Fatalf("UpsertSymbol s2: %v", err)
	}
	if err := st.AddEdge(ctx, store.Edge{FromID: s1.ID, ToID: s2.ID, Kind: store.EdgeCalls}); err != nil {
		t.Fatalf("AddEdge: %v", err)
	}

	handler := ui.NewHandler(dataDir, st, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graph", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph = %d", rec.Code)
	}

	var resp struct {
		Symbols []store.Symbol `json:"symbols"`
		Edges   []store.Edge   `json:"edges"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal /api/graph: %v", err)
	}
	if len(resp.Symbols) != 2 || len(resp.Edges) != 1 {
		t.Fatalf("expected 2 symbols and 1 edge, got symbols=%d edges=%d", len(resp.Symbols), len(resp.Edges))
	}
	if resp.Edges[0].FromID != s1.ID || resp.Edges[0].ToID != s2.ID || resp.Edges[0].Kind != store.EdgeCalls {
		t.Fatalf("unexpected edge: %+v", resp.Edges[0])
	}
}
