package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS symbols (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	language TEXT NOT NULL,
	file_path TEXT NOT NULL,
	signature TEXT NOT NULL,
	content_hash TEXT NOT NULL,
	body TEXT NOT NULL,
	start_line INTEGER NOT NULL,
	end_line INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_symbols_name ON symbols(name);
CREATE INDEX IF NOT EXISTS idx_symbols_file ON symbols(file_path);
CREATE INDEX IF NOT EXISTS idx_symbols_hash_sig ON symbols(content_hash, signature);

CREATE TABLE IF NOT EXISTS edges (
	from_id TEXT NOT NULL,
	to_id TEXT NOT NULL,
	kind TEXT NOT NULL,
	PRIMARY KEY (from_id, to_id, kind),
	FOREIGN KEY (from_id) REFERENCES symbols(id) ON DELETE CASCADE,
	FOREIGN KEY (to_id) REFERENCES symbols(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_edges_to ON edges(to_id);

CREATE TABLE IF NOT EXISTS changesets (
	id TEXT PRIMARY KEY,
	parent_id TEXT NOT NULL DEFAULT '',
	intent TEXT NOT NULL,
	semantic_diff TEXT NOT NULL,
	verification_proof TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS changeset_symbols (
	changeset_id TEXT NOT NULL,
	symbol_id TEXT NOT NULL,
	symbol_name TEXT NOT NULL,
	change_type TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (changeset_id, symbol_id, symbol_name),
	FOREIGN KEY (changeset_id) REFERENCES changesets(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_cs_symbols_id ON changeset_symbols(symbol_id);
CREATE INDEX IF NOT EXISTS idx_cs_symbols_name ON changeset_symbols(symbol_name);

CREATE VIRTUAL TABLE IF NOT EXISTS symbols_fts USING fts5(
	symbol_id UNINDEXED,
	name,
	signature,
	file_path
);

CREATE VIRTUAL TABLE IF NOT EXISTS changesets_fts USING fts5(
	changeset_id UNINDEXED,
	intent
);

CREATE TABLE IF NOT EXISTS symbol_snapshots (
	changeset_id TEXT NOT NULL,
	symbol_id TEXT NOT NULL,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	language TEXT NOT NULL,
	file_path TEXT NOT NULL,
	signature TEXT NOT NULL,
	content_hash TEXT NOT NULL,
	body TEXT NOT NULL,
	start_line INTEGER NOT NULL,
	end_line INTEGER NOT NULL,
	PRIMARY KEY (changeset_id, symbol_id),
	FOREIGN KEY (changeset_id) REFERENCES changesets(id) ON DELETE CASCADE
);
`

type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// SQLiteStore implements Store backed by SQLite in WAL mode.
type SQLiteStore struct {
	rawDB *sql.DB
	db    sqlExecer
}

// OpenSQLite opens (or creates) a SQLite database in WAL mode with foreign keys enabled.
func OpenSQLite(ctx context.Context, dbPath string) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, sqliteSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}

	st := &SQLiteStore{rawDB: db, db: db}
	if err := st.backfillChangeSetSymbols(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill changeset_symbols: %w", err)
	}
	if err := st.backfillFTS(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill fts5: %w", err)
	}
	return st, nil
}

func (s *SQLiteStore) Close() error {
	return s.rawDB.Close()
}

// WithTx executes fn inside a single SQLite transaction.
func (s *SQLiteStore) WithTx(ctx context.Context, fn func(Store) error) error {
	if s.rawDB == nil {
		return errors.New("sqlite store has no underlying db")
	}
	tx, err := s.rawDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	txStore := &SQLiteStore{rawDB: s.rawDB, db: tx}
	if err := fn(txStore); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) JournalMode(ctx context.Context) (string, error) {
	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&mode); err != nil {
		return "", fmt.Errorf("query journal_mode: %w", err)
	}
	return mode, nil
}

// UpsertSymbol inserts or updates a symbol, preserving its Symbol ID across moves and reformatting.
func (s *SQLiteStore) UpsertSymbol(ctx context.Context, sym Symbol) (Symbol, error) {
	if sym.ID == "" {
		existingID, err := s.findExistingSymbolID(ctx, sym)
		if err != nil {
			return Symbol{}, err
		}
		if existingID != "" {
			sym.ID = existingID
		} else {
			sym.ID = GenerateSymbolID(sym)
		}
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO symbols (id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			kind = excluded.kind,
			language = excluded.language,
			file_path = excluded.file_path,
			signature = excluded.signature,
			content_hash = excluded.content_hash,
			body = excluded.body,
			start_line = excluded.start_line,
			end_line = excluded.end_line
	`, sym.ID, sym.Name, sym.Kind, sym.Language, sym.FilePath, sym.Signature, sym.ContentHash, sym.Body, sym.StartLine, sym.EndLine)
	if err != nil {
		return Symbol{}, fmt.Errorf("upsert symbol %s: %w", sym.Name, err)
	}
	if err := s.upsertSymbolFTS(ctx, sym); err != nil {
		return Symbol{}, err
	}
	return sym, nil
}

func (s *SQLiteStore) findExistingSymbolID(ctx context.Context, sym Symbol) (string, error) {
	var id string
	// Priority 1: Exact same file + name + kind (in-place edit).
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM symbols WHERE file_path = ? AND name = ? AND kind = ? LIMIT 1`,
		sym.FilePath, sym.Name, sym.Kind,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("lookup symbol in file: %w", err)
	}

	// Priority 2: Moved across files with identical ContentHash + Signature + Name.
	if sym.ContentHash != "" {
		err = s.db.QueryRowContext(ctx,
			`SELECT id FROM symbols WHERE content_hash = ? AND signature = ? AND name = ? LIMIT 1`,
			sym.ContentHash, sym.Signature, sym.Name,
		).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("lookup symbol by hash: %w", err)
		}
	}

	// Priority 3: Moved across files AND edited (unique Name + Kind + Language + Signature, or unique Name + Kind + Language).
	if sym.Signature != "" {
		if uniqueID, ok, err := s.lookupUniqueSymbolID(ctx,
			`SELECT id FROM symbols WHERE name = ? AND kind = ? AND language = ? AND signature = ? LIMIT 2`,
			sym.Name, sym.Kind, sym.Language, sym.Signature,
		); err != nil {
			return "", err
		} else if ok {
			return uniqueID, nil
		}
	}
	if uniqueID, ok, err := s.lookupUniqueSymbolID(ctx,
		`SELECT id FROM symbols WHERE name = ? AND kind = ? AND language = ? LIMIT 2`,
		sym.Name, sym.Kind, sym.Language,
	); err != nil {
		return "", err
	} else if ok {
		return uniqueID, nil
	}
	return "", nil
}

func (s *SQLiteStore) lookupUniqueSymbolID(ctx context.Context, query string, args ...any) (string, bool, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return "", false, fmt.Errorf("lookup unique symbol: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", false, fmt.Errorf("scan symbol id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return "", false, err
	}
	if len(ids) == 1 {
		return ids[0], true, nil
	}
	return "", false, nil
}

// GenerateSymbolID computes the canonical deterministic Symbol ID for sym.
func GenerateSymbolID(sym Symbol) string {
	h := sha256.Sum256([]byte(sym.Language + ":" + sym.FilePath + ":" + sym.Kind + ":" + sym.Name + ":" + sym.Signature))
	return "sym_" + hex.EncodeToString(h[:8])
}

func (s *SQLiteStore) GetSymbol(ctx context.Context, id string) (Symbol, error) {
	var sym Symbol
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line
		FROM symbols WHERE id = ?
	`, id).Scan(&sym.ID, &sym.Name, &sym.Kind, &sym.Language, &sym.FilePath, &sym.Signature, &sym.ContentHash, &sym.Body, &sym.StartLine, &sym.EndLine)
	if errors.Is(err, sql.ErrNoRows) {
		return Symbol{}, ErrNotFound
	}
	if err != nil {
		return Symbol{}, fmt.Errorf("get symbol %s: %w", id, err)
	}
	return sym, nil
}

func (s *SQLiteStore) FindSymbolsByName(ctx context.Context, name string) ([]Symbol, error) {
	return s.querySymbols(ctx, `
		SELECT id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line
		FROM symbols WHERE name = ? ORDER BY file_path, start_line
	`, name)
}

func (s *SQLiteStore) ListSymbolsByFile(ctx context.Context, filePath string) ([]Symbol, error) {
	return s.querySymbols(ctx, `
		SELECT id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line
		FROM symbols WHERE file_path = ? ORDER BY start_line
	`, filePath)
}

func (s *SQLiteStore) querySymbols(ctx context.Context, query string, args ...any) ([]Symbol, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query symbols: %w", err)
	}
	defer rows.Close()

	var result []Symbol
	for rows.Next() {
		var sym Symbol
		if err := rows.Scan(&sym.ID, &sym.Name, &sym.Kind, &sym.Language, &sym.FilePath, &sym.Signature, &sym.ContentHash, &sym.Body, &sym.StartLine, &sym.EndLine); err != nil {
			return nil, fmt.Errorf("scan symbol: %w", err)
		}
		result = append(result, sym)
	}
	return result, rows.Err()
}

func (s *SQLiteStore) DeleteSymbol(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM symbols_fts WHERE symbol_id = ?`, id); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM symbols WHERE id = ?`, id)
	return err
}

func (s *SQLiteStore) AddEdge(ctx context.Context, edge Edge) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO edges (from_id, to_id, kind) VALUES (?, ?, ?)
	`, edge.FromID, edge.ToID, string(edge.Kind))
	if err != nil {
		return fmt.Errorf("add edge: %w", err)
	}
	return nil
}

func (s *SQLiteStore) GetEdgesFrom(ctx context.Context, fromID string) ([]Edge, error) {
	return s.queryEdges(ctx, `SELECT from_id, to_id, kind FROM edges WHERE from_id = ?`, fromID)
}

func (s *SQLiteStore) GetEdgesTo(ctx context.Context, toID string) ([]Edge, error) {
	return s.queryEdges(ctx, `SELECT from_id, to_id, kind FROM edges WHERE to_id = ?`, toID)
}

func (s *SQLiteStore) queryEdges(ctx context.Context, query string, arg string) ([]Edge, error) {
	rows, err := s.db.QueryContext(ctx, query, arg)
	if err != nil {
		return nil, fmt.Errorf("query edges: %w", err)
	}
	defer rows.Close()

	var result []Edge
	for rows.Next() {
		var e Edge
		var kind string
		if err := rows.Scan(&e.FromID, &e.ToID, &kind); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		e.Kind = EdgeKind(kind)
		result = append(result, e)
	}
	return result, rows.Err()
}

func (s *SQLiteStore) DeleteEdgesFrom(ctx context.Context, fromID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM edges WHERE from_id = ?`, fromID)
	return err
}

func (s *SQLiteStore) SaveChangeSet(ctx context.Context, cs ChangeSet) error {
	if cs.CreatedAt == "" {
		cs.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO changesets (id, parent_id, intent, semantic_diff, verification_proof, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, cs.ID, cs.ParentID, cs.Intent, cs.SemanticDiff, cs.VerificationProof, cs.CreatedAt)
	if err != nil {
		return fmt.Errorf("save changeset: %w", err)
	}
	if err := s.upsertChangeSetFTS(ctx, cs); err != nil {
		return err
	}
	return s.indexChangeSetSymbols(ctx, cs.ID, cs.SemanticDiff)
}

func (s *SQLiteStore) FindChangeSetsBySymbol(ctx context.Context, symbolID, symbolName string) ([]ChangeSet, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT c.id, c.parent_id, c.intent, c.semantic_diff, c.verification_proof, c.created_at
		FROM changesets c
		INNER JOIN changeset_symbols cs ON cs.changeset_id = c.id
		WHERE (? != '' AND cs.symbol_id = ?) OR (? != '' AND cs.symbol_name = ?)
		ORDER BY c.rowid DESC
	`, symbolID, symbolID, symbolName, symbolName)
	if err != nil {
		return nil, fmt.Errorf("find changesets by symbol: %w", err)
	}
	defer rows.Close()

	var result []ChangeSet
	for rows.Next() {
		var cs ChangeSet
		if err := rows.Scan(&cs.ID, &cs.ParentID, &cs.Intent, &cs.SemanticDiff, &cs.VerificationProof, &cs.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan changeset: %w", err)
		}
		result = append(result, cs)
	}
	return result, rows.Err()
}

type indexedSymbolRef struct {
	SymbolID   string
	SymbolName string
	ChangeType string
}

func extractChangeSetSymbolRefs(semanticDiff string) []indexedSymbolRef {
	if semanticDiff == "" {
		return nil
	}
	var canonical struct {
		Changes []struct {
			SymbolID   string `json:"symbol_id"`
			Name       string `json:"name"`
			ChangeType string `json:"change_type"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(semanticDiff), &canonical); err == nil && len(canonical.Changes) > 0 {
		refs := make([]indexedSymbolRef, 0, len(canonical.Changes))
		for _, c := range canonical.Changes {
			if c.SymbolID == "" && c.Name == "" {
				continue
			}
			refs = append(refs, indexedSymbolRef{
				SymbolID:   c.SymbolID,
				SymbolName: c.Name,
				ChangeType: c.ChangeType,
			})
		}
		return refs
	}
	var legacy []struct {
		SymbolID string `json:"symbol_id"`
		Name     string `json:"name"`
		Action   string `json:"action"`
	}
	if err := json.Unmarshal([]byte(semanticDiff), &legacy); err == nil && len(legacy) > 0 {
		refs := make([]indexedSymbolRef, 0, len(legacy))
		for _, c := range legacy {
			if c.SymbolID == "" && c.Name == "" {
				continue
			}
			refs = append(refs, indexedSymbolRef{
				SymbolID:   c.SymbolID,
				SymbolName: c.Name,
				ChangeType: c.Action,
			})
		}
		return refs
	}
	return nil
}

func (s *SQLiteStore) indexChangeSetSymbols(ctx context.Context, csID, semanticDiff string) error {
	for _, ref := range extractChangeSetSymbolRefs(semanticDiff) {
		if _, err := s.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO changeset_symbols (changeset_id, symbol_id, symbol_name, change_type)
			VALUES (?, ?, ?, ?)
		`, csID, ref.SymbolID, ref.SymbolName, ref.ChangeType); err != nil {
			return fmt.Errorf("index changeset symbol: %w", err)
		}
	}
	return nil
}

func (s *SQLiteStore) backfillChangeSetSymbols(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.semantic_diff
		FROM changesets c
		WHERE c.semantic_diff != ''
		  AND NOT EXISTS (SELECT 1 FROM changeset_symbols cs WHERE cs.changeset_id = c.id)
	`)
	if err != nil {
		return err
	}
	type pending struct {
		id   string
		diff string
	}
	var items []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.diff); err != nil {
			_ = rows.Close()
			return err
		}
		items = append(items, p)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range items {
		if err := s.indexChangeSetSymbols(ctx, item.id, item.diff); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) GetChangeSet(ctx context.Context, id string) (ChangeSet, error) {
	var cs ChangeSet
	err := s.db.QueryRowContext(ctx, `
		SELECT id, parent_id, intent, semantic_diff, verification_proof, created_at
		FROM changesets WHERE id = ?
	`, id).Scan(&cs.ID, &cs.ParentID, &cs.Intent, &cs.SemanticDiff, &cs.VerificationProof, &cs.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ChangeSet{}, ErrNotFound
	}
	if err != nil {
		return ChangeSet{}, fmt.Errorf("get changeset: %w", err)
	}
	return cs, nil
}

func (s *SQLiteStore) upsertSymbolFTS(ctx context.Context, sym Symbol) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM symbols_fts WHERE symbol_id = ?`, sym.ID); err != nil {
		return fmt.Errorf("delete symbols_fts: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO symbols_fts (symbol_id, name, signature, file_path) VALUES (?, ?, ?, ?)`,
		sym.ID, expandCodeTokens(sym.Name), expandCodeTokens(sym.Signature), expandCodeTokens(sym.FilePath),
	); err != nil {
		return fmt.Errorf("insert symbols_fts: %w", err)
	}
	return nil
}

func expandCodeTokens(s string) string {
	if s == "" {
		return ""
	}
	var parts []string
	parts = append(parts, s)
	var cur strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		isSep := r == '_' || r == '-' || r == '/' || r == '.' || r == ' ' || r == '(' || r == ')' || r == ',' || r == ':'
		if isSep {
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
			continue
		}
		if i > 0 && r >= 'A' && r <= 'Z' && runes[i-1] >= 'a' && runes[i-1] <= 'z' {
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return strings.Join(parts, " ")
}

func (s *SQLiteStore) upsertChangeSetFTS(ctx context.Context, cs ChangeSet) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM changesets_fts WHERE changeset_id = ?`, cs.ID); err != nil {
		return fmt.Errorf("delete changesets_fts: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO changesets_fts (changeset_id, intent) VALUES (?, ?)`,
		cs.ID, cs.Intent,
	); err != nil {
		return fmt.Errorf("insert changesets_fts: %w", err)
	}
	return nil
}

func (s *SQLiteStore) backfillFTS(ctx context.Context) error {
	symRows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.name, s.signature, s.file_path
		FROM symbols s
		WHERE NOT EXISTS (SELECT 1 FROM symbols_fts f WHERE f.symbol_id = s.id)
	`)
	if err != nil {
		return err
	}
	var syms []Symbol
	for symRows.Next() {
		var sym Symbol
		if err := symRows.Scan(&sym.ID, &sym.Name, &sym.Signature, &sym.FilePath); err != nil {
			_ = symRows.Close()
			return err
		}
		syms = append(syms, sym)
	}
	if err := symRows.Close(); err != nil {
		return err
	}
	for _, sym := range syms {
		if err := s.upsertSymbolFTS(ctx, sym); err != nil {
			return err
		}
	}

	csRows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.intent
		FROM changesets c
		WHERE c.intent != ''
		  AND NOT EXISTS (SELECT 1 FROM changesets_fts f WHERE f.changeset_id = c.id)
	`)
	if err != nil {
		return err
	}
	var css []ChangeSet
	for csRows.Next() {
		var cs ChangeSet
		if err := csRows.Scan(&cs.ID, &cs.Intent); err != nil {
			_ = csRows.Close()
			return err
		}
		css = append(css, cs)
	}
	if err := csRows.Close(); err != nil {
		return err
	}
	for _, cs := range css {
		if err := s.upsertChangeSetFTS(ctx, cs); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) SearchSymbols(ctx context.Context, query string, limit int) ([]Symbol, error) {
	ftsQuery := buildFTSQuery(query)
	if ftsQuery == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	return s.querySymbols(ctx, `
		SELECT s.id, s.name, s.kind, s.language, s.file_path, s.signature, s.content_hash, s.body, s.start_line, s.end_line
		FROM symbols_fts f
		INNER JOIN symbols s ON s.id = f.symbol_id
		WHERE symbols_fts MATCH ?
		ORDER BY rank
		LIMIT ?
	`, ftsQuery, limit)
}

func (s *SQLiteStore) SearchChangeSets(ctx context.Context, query string, limit int) ([]ChangeSet, error) {
	ftsQuery := buildFTSQuery(query)
	if ftsQuery == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.parent_id, c.intent, c.semantic_diff, c.verification_proof, c.created_at
		FROM changesets_fts f
		INNER JOIN changesets c ON c.id = f.changeset_id
		WHERE changesets_fts MATCH ?
		ORDER BY rank
		LIMIT ?
	`, ftsQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("search changesets: %w", err)
	}
	defer rows.Close()

	var result []ChangeSet
	for rows.Next() {
		var cs ChangeSet
		if err := rows.Scan(&cs.ID, &cs.ParentID, &cs.Intent, &cs.SemanticDiff, &cs.VerificationProof, &cs.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan changeset: %w", err)
		}
		result = append(result, cs)
	}
	return result, rows.Err()
}

func buildFTSQuery(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	terms := make([]string, 0, len(fields))
	for _, f := range fields {
		cleaned := strings.ReplaceAll(f, `"`, "")
		if cleaned == "" {
			continue
		}
		terms = append(terms, `"`+cleaned+`"*`)
	}
	return strings.Join(terms, " AND ")
}

func (s *SQLiteStore) SaveSymbolSnapshot(ctx context.Context, csID string, sym Symbol) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO symbol_snapshots (changeset_id, symbol_id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, csID, sym.ID, sym.Name, sym.Kind, sym.Language, sym.FilePath, sym.Signature, sym.ContentHash, sym.Body, sym.StartLine, sym.EndLine)
	if err != nil {
		return fmt.Errorf("save symbol snapshot: %w", err)
	}
	return nil
}

func (s *SQLiteStore) GetSymbolSnapshot(ctx context.Context, csID, symbolID string) (Symbol, error) {
	var sym Symbol
	err := s.db.QueryRowContext(ctx, `
		SELECT symbol_id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line
		FROM symbol_snapshots
		WHERE changeset_id = ? AND symbol_id = ?
	`, csID, symbolID).Scan(&sym.ID, &sym.Name, &sym.Kind, &sym.Language, &sym.FilePath, &sym.Signature, &sym.ContentHash, &sym.Body, &sym.StartLine, &sym.EndLine)
	if errors.Is(err, sql.ErrNoRows) {
		return Symbol{}, ErrNotFound
	}
	if err != nil {
		return Symbol{}, fmt.Errorf("get symbol snapshot: %w", err)
	}
	return sym, nil
}
