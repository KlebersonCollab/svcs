package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/store"
)

// GraphHistoryProvider implements HistoryProvider backed by store.Store and an optional SQLite DB path.
type GraphHistoryProvider struct {
	store  store.Store
	dbPath string
}

// NewGraphHistoryProvider constructs a GraphHistoryProvider for st and dbPath.
func NewGraphHistoryProvider(st store.Store, dbPath string) *GraphHistoryProvider {
	return &GraphHistoryProvider{
		store:  st,
		dbPath: dbPath,
	}
}

// Why resolves ChangeSet IDs, Symbol IDs, or Symbol Names to their causal ChangeSet history.
func (p *GraphHistoryProvider) Why(ctx context.Context, target string) ([]store.ChangeSet, error) {
	if p == nil || p.store == nil {
		return nil, errors.New("history store is required")
	}
	if target == "" {
		return []store.ChangeSet{}, nil
	}

	// 1. Direct ChangeSet ID lookup.
	if cs, err := p.store.GetChangeSet(ctx, target); err == nil {
		return []store.ChangeSet{cs}, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	// 2. Resolve candidate Symbol IDs and Names from store.
	matchIDs := map[string]bool{target: true}
	matchNames := map[string]bool{target: true}

	if sym, err := p.store.GetSymbol(ctx, target); err == nil {
		matchIDs[sym.ID] = true
		if sym.Name != "" {
			matchNames[sym.Name] = true
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("lookup symbol %s: %w", target, err)
	}

	if syms, err := p.store.FindSymbolsByName(ctx, target); err == nil {
		for _, sym := range syms {
			matchIDs[sym.ID] = true
			if sym.Name != "" {
				matchNames[sym.Name] = true
			}
		}
	} else {
		return nil, fmt.Errorf("find symbols by name %s: %w", target, err)
	}

	// 3. Scan persisted ChangeSets in reverse chronological order if DB is available.
	if p.dbPath == "" {
		return []store.ChangeSet{}, nil
	}
	if _, err := os.Stat(p.dbPath); err != nil {
		if os.IsNotExist(err) {
			return []store.ChangeSet{}, nil
		}
		return nil, fmt.Errorf("stat history db %s: %w", p.dbPath, err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)", filepath.ToSlash(p.dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open history db: %w", err)
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `
		SELECT id, parent_id, intent, semantic_diff, verification_proof, created_at
		FROM changesets
		ORDER BY rowid DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("query changesets: %w", err)
	}
	defer rows.Close()

	history := make([]store.ChangeSet, 0)
	for rows.Next() {
		var cs store.ChangeSet
		if err := rows.Scan(&cs.ID, &cs.ParentID, &cs.Intent, &cs.SemanticDiff, &cs.VerificationProof, &cs.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan changeset: %w", err)
		}
		if cs.SemanticDiff == "" {
			continue
		}
		var diff graph.SemanticDiff
		if err := json.Unmarshal([]byte(cs.SemanticDiff), &diff); err != nil {
			continue
		}
		for _, ch := range diff.Changes {
			if matchIDs[ch.SymbolID] || matchNames[ch.Name] {
				history = append(history, cs)
				break
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate changesets: %w", err)
	}

	return history, nil
}
