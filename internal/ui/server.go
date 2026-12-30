package ui

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

//go:embed static/index.html
var staticFS embed.FS

var defaultMCPTools = []string{
	"graph_query",
	"namespace_fork",
	"namespace_list",
	"namespace_discard",
	"symbol_patch",
	"symbol_delete",
	"merge_simulate",
	"history_why",
	"namespace_verify",
	"namespace_commit",
	"plugin_call",
}

// PluginConfig describes an external JSON-RPC stdio plugin configured in .svcs/config.json.
type PluginConfig struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

// Config represents persisted SVCS repository settings in .svcs/config.json.
type Config struct {
	GoTestCmd                  string         `json:"go_test_cmd"`
	PythonTestCmd              string         `json:"python_test_cmd"`
	VerificationTimeoutSeconds int            `json:"verification_timeout_seconds"`
	MCPHTTPAddr                string         `json:"mcp_http_addr"`
	Plugins                    []PluginConfig `json:"plugins,omitempty"`
}

func DefaultConfig() Config {
	return Config{
		GoTestCmd:                  "go test ./...",
		PythonTestCmd:              "pytest",
		VerificationTimeoutSeconds: 30,
		MCPHTTPAddr:                "127.0.0.1:7431",
	}
}

// Handler serves the embedded SVCS Cockpit UI and traceability/config JSON APIs.
type Handler struct {
	dataDir string
	store   store.Store
	mgr     *namespace.Manager
	mux     *http.ServeMux
}

// NewHandler creates a Cockpit HTTP handler bound to dataDir, store, and namespace manager.
func NewHandler(dataDir string, st store.Store, mgr *namespace.Manager) *Handler {
	h := &Handler{
		dataDir: dataDir,
		store:   st,
		mgr:     mgr,
		mux:     http.NewServeMux(),
	}
	h.mux.HandleFunc("/", h.handleIndex)
	h.mux.HandleFunc("/api/status", h.handleStatus)
	h.mux.HandleFunc("/api/graph", h.handleGraph)
	h.mux.HandleFunc("/api/namespaces", h.handleNamespaces)
	h.mux.HandleFunc("/api/changesets", h.handleChangeSets)
	h.mux.HandleFunc("/api/config", h.handleConfig)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "ui asset missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	syms, edges, csCount := h.readGraphCounts(ctx)
	nsCount := 0
	if h.mgr != nil {
		if list, err := h.mgr.List(ctx); err == nil {
			nsCount = len(list)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"symbol_count":    syms,
		"edge_count":      edges,
		"namespace_count": nsCount,
		"changeset_count": csCount,
		"git_head":        h.readGitHead(),
		"mcp_tools":       defaultMCPTools,
	})
}

func (h *Handler) handleGraph(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	symbols := h.readAllSymbols(ctx)
	edges := h.readAllEdges(ctx)
	writeJSON(w, http.StatusOK, map[string]any{"symbols": symbols, "edges": edges})
}

func (h *Handler) handleNamespaces(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	type nsView struct {
		IntentID      string `json:"intent_id"`
		BaseChangeSet string `json:"base_changeset"`
		CreatedAt     string `json:"created_at"`
		OverlayCount  int    `json:"overlay_count"`
	}
	var out []nsView
	if h.mgr != nil {
		if list, err := h.mgr.List(ctx); err == nil {
			for _, ns := range list {
				syms, _ := h.mgr.ListOverlaySymbols(ctx, ns.IntentID)
				out = append(out, nsView{
					IntentID:      ns.IntentID,
					BaseChangeSet: ns.BaseChangeSetID,
					CreatedAt:     ns.CreatedAt,
					OverlayCount:  len(syms),
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"namespaces": out})
}

func (h *Handler) handleChangeSets(w http.ResponseWriter, r *http.Request) {
	list := h.readAllChangeSets(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"changesets": list})
}

func (h *Handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	cfgPath := filepath.Join(h.dataDir, "config.json")
	switch r.Method {
	case http.MethodGet:
		cfg := DefaultConfig()
		if data, err := os.ReadFile(cfgPath); err == nil {
			_ = json.Unmarshal(data, &cfg)
		}
		writeJSON(w, http.StatusOK, cfg)
	case http.MethodPost:
		var cfg Config
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if cfg.VerificationTimeoutSeconds <= 0 {
			http.Error(w, "verification_timeout_seconds must be > 0", http.StatusBadRequest)
			return
		}
		if err := os.MkdirAll(h.dataDir, 0o755); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := os.WriteFile(cfgPath, data, 0o644); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, cfg)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) openGraphDB() (*sql.DB, error) {
	dbPath := filepath.Join(h.dataDir, "svcs.db")
	if _, err := os.Stat(dbPath); err != nil {
		return nil, err
	}
	return sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(2000)", filepath.ToSlash(dbPath)))
}

func (h *Handler) readGraphCounts(ctx context.Context) (int, int, int) {
	db, err := h.openGraphDB()
	if err != nil {
		return 0, 0, 0
	}
	defer db.Close()

	var syms, edges, css int
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM symbols").Scan(&syms)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM edges").Scan(&edges)
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM changesets").Scan(&css)
	return syms, edges, css
}

func (h *Handler) readAllSymbols(ctx context.Context) []store.Symbol {
	db, err := h.openGraphDB()
	if err != nil {
		return nil
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, "SELECT id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line FROM symbols ORDER BY file_path, start_line LIMIT 5000")
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []store.Symbol
	for rows.Next() {
		var s store.Symbol
		if err := rows.Scan(&s.ID, &s.Name, &s.Kind, &s.Language, &s.FilePath, &s.Signature, &s.ContentHash, &s.Body, &s.StartLine, &s.EndLine); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func (h *Handler) readAllEdges(ctx context.Context) []store.Edge {
	db, err := h.openGraphDB()
	if err != nil {
		return nil
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, "SELECT from_id, to_id, kind FROM edges LIMIT 10000")
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []store.Edge
	for rows.Next() {
		var e store.Edge
		if err := rows.Scan(&e.FromID, &e.ToID, &e.Kind); err == nil {
			out = append(out, e)
		}
	}
	return out
}

func (h *Handler) readAllChangeSets(ctx context.Context) []store.ChangeSet {
	db, err := h.openGraphDB()
	if err != nil {
		return nil
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, "SELECT id, parent_id, intent, semantic_diff, verification_proof, created_at FROM changesets ORDER BY rowid DESC LIMIT 1000")
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []store.ChangeSet
	for rows.Next() {
		var c store.ChangeSet
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Intent, &c.SemanticDiff, &c.VerificationProof, &c.CreatedAt); err == nil {
			out = append(out, c)
		}
	}
	return out
}

func (h *Handler) readGitHead() string {
	data, err := os.ReadFile(filepath.Join(h.dataDir, "bridge_state.json"))
	if err != nil {
		return ""
	}
	var st struct {
		LastSyncedSHA string `json:"last_synced_sha"`
	}
	_ = json.Unmarshal(data, &st)
	return st.LastSyncedSHA
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
