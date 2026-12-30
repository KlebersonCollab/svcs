package namespace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/kleber/svcs/internal/store"
)

var (
	ErrInvalidIntentID    = errors.New("invalid intent id")
	ErrNamespaceExists    = errors.New("namespace already exists")
	ErrNamespaceNotFound  = errors.New("namespace not found")
	ErrInvalidSymbolPatch = errors.New("invalid symbol patch")
)

const namespaceSchema = `
CREATE TABLE IF NOT EXISTS namespaces (
	intent_id TEXT PRIMARY KEY,
	base_changeset_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS namespace_symbols (
	intent_id TEXT NOT NULL,
	id TEXT NOT NULL,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	language TEXT NOT NULL,
	file_path TEXT NOT NULL,
	signature TEXT NOT NULL,
	content_hash TEXT NOT NULL,
	body TEXT NOT NULL,
	start_line INTEGER NOT NULL,
	end_line INTEGER NOT NULL,
	PRIMARY KEY (intent_id, id),
	FOREIGN KEY (intent_id) REFERENCES namespaces(intent_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_ns_symbols_name ON namespace_symbols(intent_id, name);

CREATE TABLE IF NOT EXISTS namespace_edges (
	intent_id TEXT NOT NULL,
	from_id TEXT NOT NULL,
	to_id TEXT NOT NULL,
	kind TEXT NOT NULL,
	PRIMARY KEY (intent_id, from_id, to_id, kind),
	FOREIGN KEY (intent_id) REFERENCES namespaces(intent_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_ns_edges_to ON namespace_edges(intent_id, to_id);

CREATE TABLE IF NOT EXISTS namespace_deletions (
	intent_id TEXT NOT NULL,
	symbol_id TEXT NOT NULL,
	PRIMARY KEY (intent_id, symbol_id),
	FOREIGN KEY (intent_id) REFERENCES namespaces(intent_id) ON DELETE CASCADE
);
`

// Namespace represents an isolated Copy-on-Write Intent Namespace backed by SQLite overlay rows.
type Namespace struct {
	IntentID        string
	BaseChangeSetID string
	CreatedAt       string
}

// Manager manages Copy-on-Write Intent Namespaces over a base store.Store.
type Manager struct {
	db   *sql.DB
	base store.Store
}

// OpenManager opens the SQLite CoW overlay tables at dbPath and links them to base.
func OpenManager(ctx context.Context, dbPath string, base store.Store) (*Manager, error) {
	if base == nil {
		return nil, errors.New("base store is required")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create namespace db dir: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open namespace sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, namespaceSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init namespace schema: %w", err)
	}

	return &Manager{db: db, base: base}, nil
}

// Close closes the underlying overlay database handle.
func (m *Manager) Close() error {
	return m.db.Close()
}

// BaseStore returns the underlying base AST Graph store.
func (m *Manager) BaseStore() store.Store {
	return m.base
}

func validateIntentID(intentID string) error {
	if intentID == "" || strings.ContainsAny(intentID, "/\\ \t\r\n") {
		return fmt.Errorf("%w: %q", ErrInvalidIntentID, intentID)
	}
	return nil
}

// Fork creates a new Intent Namespace pointing to baseChangeSetID without copying base symbols.
func (m *Manager) Fork(ctx context.Context, intentID, baseChangeSetID string) (Namespace, error) {
	if err := validateIntentID(intentID); err != nil {
		return Namespace{}, err
	}

	if _, err := m.Get(ctx, intentID); err == nil {
		return Namespace{}, fmt.Errorf("%w: %s", ErrNamespaceExists, intentID)
	} else if !errors.Is(err, ErrNamespaceNotFound) {
		return Namespace{}, err
	}

	ns := Namespace{
		IntentID:        intentID,
		BaseChangeSetID: baseChangeSetID,
		CreatedAt:       time.Now().UTC().Format(time.RFC3339Nano),
	}
	_, err := m.db.ExecContext(ctx,
		`INSERT INTO namespaces (intent_id, base_changeset_id, created_at) VALUES (?, ?, ?)`,
		ns.IntentID, ns.BaseChangeSetID, ns.CreatedAt,
	)
	if err != nil {
		return Namespace{}, fmt.Errorf("fork namespace %s: %w", intentID, err)
	}
	return ns, nil
}

// Get retrieves metadata for an active Intent Namespace.
func (m *Manager) Get(ctx context.Context, intentID string) (Namespace, error) {
	var ns Namespace
	err := m.db.QueryRowContext(ctx,
		`SELECT intent_id, base_changeset_id, created_at FROM namespaces WHERE intent_id = ?`,
		intentID,
	).Scan(&ns.IntentID, &ns.BaseChangeSetID, &ns.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Namespace{}, fmt.Errorf("%w: %s", ErrNamespaceNotFound, intentID)
	}
	if err != nil {
		return Namespace{}, fmt.Errorf("get namespace %s: %w", intentID, err)
	}
	return ns, nil
}

// List returns all active Intent Namespaces ordered by creation time.
func (m *Manager) List(ctx context.Context) ([]Namespace, error) {
	rows, err := m.db.QueryContext(ctx,
		`SELECT intent_id, base_changeset_id, created_at FROM namespaces ORDER BY created_at ASC, intent_id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list namespaces: %w", err)
	}
	defer rows.Close()

	var out []Namespace
	for rows.Next() {
		var ns Namespace
		if err := rows.Scan(&ns.IntentID, &ns.BaseChangeSetID, &ns.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan namespace: %w", err)
		}
		out = append(out, ns)
	}
	return out, rows.Err()
}

// Discard deletes an Intent Namespace and all of its CoW overlay rows.
func (m *Manager) Discard(ctx context.Context, intentID string) error {
	res, err := m.db.ExecContext(ctx, `DELETE FROM namespaces WHERE intent_id = ?`, intentID)
	if err != nil {
		return fmt.Errorf("discard namespace %s: %w", intentID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("discard rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", ErrNamespaceNotFound, intentID)
	}
	return nil
}

// DeleteSymbol marks symbolID as deleted inside intentID (tombstone for base symbols, removal for overlay-only symbols).
func (m *Manager) DeleteSymbol(ctx context.Context, intentID, symbolID string) error {
	if _, err := m.Get(ctx, intentID); err != nil {
		return err
	}
	if symbolID == "" {
		return fmt.Errorf("%w: empty symbol id", store.ErrNotFound)
	}
	if _, err := m.GetSymbol(ctx, intentID, symbolID); err != nil {
		return err
	}

	if _, err := m.db.ExecContext(ctx,
		`DELETE FROM namespace_edges WHERE intent_id = ? AND (from_id = ? OR to_id = ?)`,
		intentID, symbolID, symbolID,
	); err != nil {
		return fmt.Errorf("delete overlay edges for %s: %w", symbolID, err)
	}
	if _, err := m.db.ExecContext(ctx,
		`DELETE FROM namespace_symbols WHERE intent_id = ? AND id = ?`,
		intentID, symbolID,
	); err != nil {
		return fmt.Errorf("delete overlay symbol %s: %w", symbolID, err)
	}

	if _, err := m.base.GetSymbol(ctx, symbolID); err == nil {
		if _, err := m.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO namespace_deletions (intent_id, symbol_id) VALUES (?, ?)`,
			intentID, symbolID,
		); err != nil {
			return fmt.Errorf("record tombstone for %s: %w", symbolID, err)
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("check base symbol %s: %w", symbolID, err)
	}
	return nil
}

// ListDeletedSymbolIDs returns all base symbol IDs tombstoned inside intentID.
func (m *Manager) ListDeletedSymbolIDs(ctx context.Context, intentID string) ([]string, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return nil, err
	}
	rows, err := m.db.QueryContext(ctx,
		`SELECT symbol_id FROM namespace_deletions WHERE intent_id = ? ORDER BY symbol_id ASC`,
		intentID,
	)
	if err != nil {
		return nil, fmt.Errorf("list deleted symbols: %w", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan deleted symbol id: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (m *Manager) isDeletedSymbol(ctx context.Context, intentID, symbolID string) (bool, error) {
	var count int
	err := m.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM namespace_deletions WHERE intent_id = ? AND symbol_id = ?`,
		intentID, symbolID,
	).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("check tombstone %s: %w", symbolID, err)
	}
	return count > 0, nil
}

// GetSymbol resolves symbolID from the namespace overlay first, falling back to the base store.
func (m *Manager) GetSymbol(ctx context.Context, intentID, symbolID string) (store.Symbol, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return store.Symbol{}, err
	}
	if symbolID == "" {
		return store.Symbol{}, fmt.Errorf("%w: empty symbol id", store.ErrNotFound)
	}
	if deleted, err := m.isDeletedSymbol(ctx, intentID, symbolID); err != nil {
		return store.Symbol{}, err
	} else if deleted {
		return store.Symbol{}, store.ErrNotFound
	}

	var sym store.Symbol
	err := m.db.QueryRowContext(ctx, `
		SELECT id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line
		FROM namespace_symbols
		WHERE intent_id = ? AND id = ?
	`, intentID, symbolID).Scan(
		&sym.ID, &sym.Name, &sym.Kind, &sym.Language, &sym.FilePath,
		&sym.Signature, &sym.ContentHash, &sym.Body, &sym.StartLine, &sym.EndLine,
	)
	if err == nil {
		return sym, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return store.Symbol{}, fmt.Errorf("get overlay symbol %s: %w", symbolID, err)
	}

	return m.base.GetSymbol(ctx, symbolID)
}

// FindSymbolsByName resolves symbols by name across the namespace overlay and base store.
func (m *Manager) FindSymbolsByName(ctx context.Context, intentID, name string) ([]store.Symbol, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return nil, err
	}

	rows, err := m.db.QueryContext(ctx, `
		SELECT id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line
		FROM namespace_symbols
		WHERE intent_id = ? AND name = ?
	`, intentID, name)
	if err != nil {
		return nil, fmt.Errorf("find overlay symbols %s: %w", name, err)
	}
	defer rows.Close()

	seen := make(map[string]bool)
	var out []store.Symbol
	for rows.Next() {
		var sym store.Symbol
		if err := rows.Scan(
			&sym.ID, &sym.Name, &sym.Kind, &sym.Language, &sym.FilePath,
			&sym.Signature, &sym.ContentHash, &sym.Body, &sym.StartLine, &sym.EndLine,
		); err != nil {
			return nil, fmt.Errorf("scan overlay symbol: %w", err)
		}
		seen[sym.ID] = true
		out = append(out, sym)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	baseSyms, err := m.base.FindSymbolsByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if len(baseSyms) > 0 {
		// Suppress any base symbol overridden (even if renamed) or tombstoned in this namespace overlay.
		ovIDs, err := m.db.QueryContext(ctx, `SELECT id FROM namespace_symbols WHERE intent_id = ?`, intentID)
		if err != nil {
			return nil, fmt.Errorf("list overlay symbol ids: %w", err)
		}
		for ovIDs.Next() {
			var ovID string
			if scanErr := ovIDs.Scan(&ovID); scanErr == nil {
				seen[ovID] = true
			}
		}
		_ = ovIDs.Close()

		delIDs, err := m.ListDeletedSymbolIDs(ctx, intentID)
		if err != nil {
			return nil, err
		}
		for _, delID := range delIDs {
			seen[delID] = true
		}
	}
	for _, sym := range baseSyms {
		if !seen[sym.ID] {
			out = append(out, sym)
		}
	}
	return out, nil
}

// ListOverlaySymbols returns only the symbols modified or added inside intentID.
func (m *Manager) ListOverlaySymbols(ctx context.Context, intentID string) ([]store.Symbol, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return nil, err
	}

	rows, err := m.db.QueryContext(ctx, `
		SELECT id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line
		FROM namespace_symbols
		WHERE intent_id = ?
		ORDER BY file_path ASC, start_line ASC, id ASC
	`, intentID)
	if err != nil {
		return nil, fmt.Errorf("list overlay symbols: %w", err)
	}
	defer rows.Close()

	var out []store.Symbol
	for rows.Next() {
		var sym store.Symbol
		if err := rows.Scan(
			&sym.ID, &sym.Name, &sym.Kind, &sym.Language, &sym.FilePath,
			&sym.Signature, &sym.ContentHash, &sym.Body, &sym.StartLine, &sym.EndLine,
		); err != nil {
			return nil, fmt.Errorf("scan overlay symbol: %w", err)
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

// ListOverlayEdges returns all edges recorded in the namespace overlay.
func (m *Manager) ListOverlayEdges(ctx context.Context, intentID string) ([]store.Edge, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return nil, err
	}

	rows, err := m.db.QueryContext(ctx, `
		SELECT from_id, to_id, kind
		FROM namespace_edges
		WHERE intent_id = ?
		ORDER BY from_id ASC, to_id ASC, kind ASC
	`, intentID)
	if err != nil {
		return nil, fmt.Errorf("list overlay edges: %w", err)
	}
	defer rows.Close()

	var out []store.Edge
	for rows.Next() {
		var e store.Edge
		if err := rows.Scan(&e.FromID, &e.ToID, &e.Kind); err != nil {
			return nil, fmt.Errorf("scan overlay edge: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EffectiveEdgesFrom returns outgoing edges for fromID in intentID (overlay if patched, else base).
func (m *Manager) EffectiveEdgesFrom(ctx context.Context, intentID, fromID string) ([]store.Edge, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return nil, err
	}

	var count int
	err := m.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM namespace_symbols WHERE intent_id = ? AND id = ?`,
		intentID, fromID,
	).Scan(&count)
	if err != nil {
		return nil, fmt.Errorf("check overlay symbol %s: %w", fromID, err)
	}

	if count > 0 {
		rows, err := m.db.QueryContext(ctx,
			`SELECT from_id, to_id, kind FROM namespace_edges WHERE intent_id = ? AND from_id = ?`,
			intentID, fromID,
		)
		if err != nil {
			return nil, fmt.Errorf("query overlay edges from %s: %w", fromID, err)
		}
		defer rows.Close()

		var out []store.Edge
		for rows.Next() {
			var e store.Edge
			if err := rows.Scan(&e.FromID, &e.ToID, &e.Kind); err != nil {
				return nil, fmt.Errorf("scan overlay edge: %w", err)
			}
			out = append(out, e)
		}
		return out, rows.Err()
	}

	return m.base.GetEdgesFrom(ctx, fromID)
}

// EffectiveEdgesTo returns incoming edges to toID in intentID, accounting for callers overridden in the overlay.
func (m *Manager) EffectiveEdgesTo(ctx context.Context, intentID, toID string) ([]store.Edge, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return nil, err
	}

	overriddenCallers := make(map[string]bool)
	overlaySyms, err := m.ListOverlaySymbols(ctx, intentID)
	if err != nil {
		return nil, err
	}
	for _, s := range overlaySyms {
		overriddenCallers[s.ID] = true
	}
	delIDs, err := m.ListDeletedSymbolIDs(ctx, intentID)
	if err != nil {
		return nil, err
	}
	for _, id := range delIDs {
		overriddenCallers[id] = true
	}

	seen := make(map[store.Edge]bool)
	var out []store.Edge

	rows, err := m.db.QueryContext(ctx,
		`SELECT from_id, to_id, kind FROM namespace_edges WHERE intent_id = ? AND to_id = ?`,
		intentID, toID,
	)
	if err != nil {
		return nil, fmt.Errorf("query overlay edges to %s: %w", toID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var e store.Edge
		if err := rows.Scan(&e.FromID, &e.ToID, &e.Kind); err != nil {
			return nil, fmt.Errorf("scan overlay edge: %w", err)
		}
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	baseEdges, err := m.base.GetEdgesTo(ctx, toID)
	if err != nil {
		return nil, err
	}
	for _, e := range baseEdges {
		if overriddenCallers[e.FromID] {
			continue
		}
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out, nil
}
