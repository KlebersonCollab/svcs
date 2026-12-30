package namespace

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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

CREATE TABLE IF NOT EXISTS namespace_base_hashes (
	intent_id TEXT NOT NULL,
	symbol_id TEXT NOT NULL,
	base_content_hash TEXT NOT NULL,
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

	if baseSym, err := m.base.GetSymbol(ctx, symbolID); err == nil {
		if err := m.recordBaseHash(ctx, intentID, symbolID, baseSym.ContentHash); err != nil {
			return err
		}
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

// ComputeOverlayHash returns a deterministic SHA-256 hex digest of all overlay symbols and tombstones in intentID.
func (m *Manager) ComputeOverlayHash(ctx context.Context, intentID string) (string, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return "", err
	}
	overlaySyms, err := m.ListOverlaySymbols(ctx, intentID)
	if err != nil {
		return "", err
	}
	delIDs, err := m.ListDeletedSymbolIDs(ctx, intentID)
	if err != nil {
		return "", err
	}

	sort.Slice(overlaySyms, func(i, j int) bool {
		return overlaySyms[i].ID < overlaySyms[j].ID
	})
	sort.Strings(delIDs)

	h := sha256.New()
	h.Write([]byte("intent:" + intentID + "\n"))
	for _, s := range overlaySyms {
		h.Write([]byte("sym:" + s.ID + "|" + s.FilePath + "|" + s.Kind + "|" + s.Name + "|" + s.Signature + "|" + s.ContentHash + "\n"))
	}
	for _, id := range delIDs {
		h.Write([]byte("del:" + id + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// BaseDrift describes a symbol whose base store state changed after being touched by an Intent Namespace.
type BaseDrift struct {
	SymbolID    string `json:"symbol_id"`
	SymbolName  string `json:"symbol_name"`
	FilePath    string `json:"file_path"`
	ForkHash    string `json:"fork_hash"`
	CurrentHash string `json:"current_hash"`
}

// RebaseConflict describes a base-drift conflict encountered during namespace_rebase.
type RebaseConflict struct {
	SymbolID   string `json:"symbol_id"`
	SymbolName string `json:"symbol_name"`
	FilePath   string `json:"file_path"`
	Reason     string `json:"reason"`
}

// RebaseResult summarizes the outcome of namespace_rebase.
type RebaseResult struct {
	IntentID        string           `json:"intent_id"`
	BaseChangeSetID string           `json:"base_changeset_id"`
	Rebased         bool             `json:"rebased"`
	Conflicts       []RebaseConflict `json:"conflicts"`
}

// SymbolOverlap records a shared symbol touched by another active namespace.
type SymbolOverlap struct {
	SymbolID   string   `json:"symbol_id"`
	Namespaces []string `json:"namespaces"`
}

// NamespaceLeaseInfo extends Namespace with touched symbols and advisory overlaps.
type NamespaceLeaseInfo struct {
	Namespace
	TouchedSymbols []string        `json:"touched_symbols"`
	Overlaps       []SymbolOverlap `json:"overlaps"`
}

func (m *Manager) recordBaseHash(ctx context.Context, intentID, symbolID, baseContentHash string) error {
	if baseContentHash == "" {
		return nil
	}
	_, err := m.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO namespace_base_hashes (intent_id, symbol_id, base_content_hash)
		VALUES (?, ?, ?)
	`, intentID, symbolID, baseContentHash)
	if err != nil {
		return fmt.Errorf("record base hash for %s: %w", symbolID, err)
	}
	return nil
}

// DetectBaseDrift returns any symbols touched in intentID whose base ContentHash has diverged.
func (m *Manager) DetectBaseDrift(ctx context.Context, intentID string) ([]BaseDrift, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return nil, err
	}
	rows, err := m.db.QueryContext(ctx, `
		SELECT symbol_id, base_content_hash FROM namespace_base_hashes WHERE intent_id = ?
	`, intentID)
	if err != nil {
		return nil, fmt.Errorf("query base hashes: %w", err)
	}
	type tracked struct {
		id   string
		hash string
	}
	var items []tracked
	for rows.Next() {
		var t tracked
		if err := rows.Scan(&t.id, &t.hash); err != nil {
			_ = rows.Close()
			return nil, err
		}
		items = append(items, t)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	var drifts []BaseDrift
	for _, item := range items {
		cur, err := m.base.GetSymbol(ctx, item.id)
		if errors.Is(err, store.ErrNotFound) {
			drifts = append(drifts, BaseDrift{
				SymbolID:    item.id,
				ForkHash:    item.hash,
				CurrentHash: "deleted",
			})
			continue
		}
		if err != nil {
			return nil, err
		}
		if cur.ContentHash != item.hash {
			drifts = append(drifts, BaseDrift{
				SymbolID:    item.id,
				SymbolName:  cur.Name,
				FilePath:    cur.FilePath,
				ForkHash:    item.hash,
				CurrentHash: cur.ContentHash,
			})
		}
	}
	return drifts, nil
}

// Rebase checks base drift for intentID and updates base_changeset_id + base hashes if conflict-free.
func (m *Manager) Rebase(ctx context.Context, intentID, baseChangeSetID string) (RebaseResult, error) {
	ns, err := m.Get(ctx, intentID)
	if err != nil {
		return RebaseResult{}, err
	}
	drifts, err := m.DetectBaseDrift(ctx, intentID)
	if err != nil {
		return RebaseResult{}, err
	}

	overlayMap := make(map[string]store.Symbol)
	if overlaySyms, err := m.ListOverlaySymbols(ctx, intentID); err == nil {
		for _, s := range overlaySyms {
			overlayMap[s.ID] = s
		}
	}

	var conflicts []RebaseConflict
	for _, d := range drifts {
		if ov, ok := overlayMap[d.SymbolID]; ok && ov.ContentHash == d.CurrentHash {
			continue
		}
		conflicts = append(conflicts, RebaseConflict{
			SymbolID:   d.SymbolID,
			SymbolName: d.SymbolName,
			FilePath:   d.FilePath,
			Reason:     fmt.Sprintf("base symbol changed since fork (%s -> %s)", d.ForkHash, d.CurrentHash),
		})
	}
	if len(conflicts) > 0 {
		return RebaseResult{
			IntentID:        intentID,
			BaseChangeSetID: ns.BaseChangeSetID,
			Rebased:         false,
			Conflicts:       conflicts,
		}, nil
	}

	newBase := baseChangeSetID
	if newBase == "" {
		newBase = ns.BaseChangeSetID
	}
	if _, err := m.db.ExecContext(ctx,
		`UPDATE namespaces SET base_changeset_id = ? WHERE intent_id = ?`,
		newBase, intentID,
	); err != nil {
		return RebaseResult{}, fmt.Errorf("update base_changeset_id: %w", err)
	}
	for _, d := range drifts {
		if _, err := m.db.ExecContext(ctx,
			`UPDATE namespace_base_hashes SET base_content_hash = ? WHERE intent_id = ? AND symbol_id = ?`,
			d.CurrentHash, intentID, d.SymbolID,
		); err != nil {
			return RebaseResult{}, fmt.Errorf("update base hash for %s: %w", d.SymbolID, err)
		}
	}

	return RebaseResult{
		IntentID:        intentID,
		BaseChangeSetID: newBase,
		Rebased:         true,
		Conflicts:       []RebaseConflict{},
	}, nil
}

// RevertSymbol restores symbolID inside intentID from targetChangeSetID (or clears uncommitted overlay edits if empty).
func (m *Manager) RevertSymbol(ctx context.Context, intentID, symbolID, targetChangeSetID string) (store.Symbol, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return store.Symbol{}, err
	}
	if symbolID == "" {
		return store.Symbol{}, fmt.Errorf("%w: symbol_id is required", store.ErrNotFound)
	}

	if targetChangeSetID == "" {
		if _, err := m.db.ExecContext(ctx,
			`DELETE FROM namespace_edges WHERE intent_id = ? AND from_id = ?`,
			intentID, symbolID,
		); err != nil {
			return store.Symbol{}, err
		}
		if _, err := m.db.ExecContext(ctx,
			`DELETE FROM namespace_symbols WHERE intent_id = ? AND id = ?`,
			intentID, symbolID,
		); err != nil {
			return store.Symbol{}, err
		}
		if _, err := m.db.ExecContext(ctx,
			`DELETE FROM namespace_deletions WHERE intent_id = ? AND symbol_id = ?`,
			intentID, symbolID,
		); err != nil {
			return store.Symbol{}, err
		}
		if _, err := m.db.ExecContext(ctx,
			`DELETE FROM namespace_base_hashes WHERE intent_id = ? AND symbol_id = ?`,
			intentID, symbolID,
		); err != nil {
			return store.Symbol{}, err
		}
		sym, err := m.base.GetSymbol(ctx, symbolID)
		if errors.Is(err, store.ErrNotFound) {
			return store.Symbol{ID: symbolID}, nil
		}
		return sym, err
	}

	snap, err := m.base.GetSymbolSnapshot(ctx, targetChangeSetID, symbolID)
	if err != nil {
		return store.Symbol{}, err
	}
	return m.PatchSymbol(ctx, intentID, symbolID, snap.Body)
}

// ApplyMergedState populates targetNS with combined symbols, edges, and tombstones atomically.
func (m *Manager) ApplyMergedState(ctx context.Context, targetNS string, syms []store.Symbol, edges []store.Edge, deletedIDs []string) error {
	for _, sym := range syms {
		var symEdges []store.Edge
		for _, e := range edges {
			if e.FromID == sym.ID {
				symEdges = append(symEdges, e)
			}
		}
		if err := m.saveOverlaySymbol(ctx, targetNS, sym, symEdges); err != nil {
			return err
		}
		if baseSym, err := m.base.GetSymbol(ctx, sym.ID); err == nil {
			if err := m.recordBaseHash(ctx, targetNS, sym.ID, baseSym.ContentHash); err != nil {
				return err
			}
		}
	}
	for _, id := range deletedIDs {
		if _, err := m.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO namespace_deletions (intent_id, symbol_id) VALUES (?, ?)`,
			targetNS, id,
		); err != nil {
			return fmt.Errorf("apply merged tombstone %s: %w", id, err)
		}
		if baseSym, err := m.base.GetSymbol(ctx, id); err == nil {
			if err := m.recordBaseHash(ctx, targetNS, id, baseSym.ContentHash); err != nil {
				return err
			}
		}
	}
	return nil
}

// CompetingNamespacesForSymbol returns other active namespace IDs currently touching symbolID.
func (m *Manager) CompetingNamespacesForSymbol(ctx context.Context, intentID, symbolID string) ([]string, error) {
	all, err := m.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ns := range all {
		if ns.IntentID == intentID {
			continue
		}
		var count int
		_ = m.db.QueryRowContext(ctx, `
			SELECT (
				(SELECT COUNT(1) FROM namespace_symbols WHERE intent_id = ? AND id = ?) +
				(SELECT COUNT(1) FROM namespace_deletions WHERE intent_id = ? AND symbol_id = ?)
			)
		`, ns.IntentID, symbolID, ns.IntentID, symbolID).Scan(&count)
		if count > 0 {
			out = append(out, ns.IntentID)
		}
	}
	sort.Strings(out)
	return out, nil
}

// ListWithLeases returns all active namespaces with touched_symbols and advisory overlaps.
func (m *Manager) ListWithLeases(ctx context.Context) ([]NamespaceLeaseInfo, error) {
	all, err := m.List(ctx)
	if err != nil {
		return nil, err
	}

	symOwners := make(map[string][]string)
	touchedByNS := make(map[string][]string, len(all))
	for _, ns := range all {
		seen := make(map[string]bool)
		var touched []string
		if syms, err := m.ListOverlaySymbols(ctx, ns.IntentID); err == nil {
			for _, s := range syms {
				if !seen[s.ID] {
					seen[s.ID] = true
					touched = append(touched, s.ID)
					symOwners[s.ID] = append(symOwners[s.ID], ns.IntentID)
				}
			}
		}
		if dels, err := m.ListDeletedSymbolIDs(ctx, ns.IntentID); err == nil {
			for _, id := range dels {
				if !seen[id] {
					seen[id] = true
					touched = append(touched, id)
					symOwners[id] = append(symOwners[id], ns.IntentID)
				}
			}
		}
		sort.Strings(touched)
		touchedByNS[ns.IntentID] = touched
	}

	out := make([]NamespaceLeaseInfo, 0, len(all))
	for _, ns := range all {
		touched := touchedByNS[ns.IntentID]
		if touched == nil {
			touched = []string{}
		}
		overlaps := []SymbolOverlap{}
		for _, symID := range touched {
			var others []string
			for _, owner := range symOwners[symID] {
				if owner != ns.IntentID {
					others = append(others, owner)
				}
			}
			if len(others) > 0 {
				sort.Strings(others)
				overlaps = append(overlaps, SymbolOverlap{
					SymbolID:   symID,
					Namespaces: others,
				})
			}
		}
		out = append(out, NamespaceLeaseInfo{
			Namespace:      ns,
			TouchedSymbols: touched,
			Overlaps:       overlaps,
		})
	}
	return out, nil
}
