package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

	return &SQLiteStore{rawDB: db, db: db}, nil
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
