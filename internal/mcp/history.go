package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/kleber/svcs/internal/store"
)

// GraphHistoryProvider implements HistoryProvider backed by indexed store.Store queries.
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

	// 2. Collect candidate Symbol IDs and Names from store.
	matchIDs := []string{target}
	matchNames := []string{target}
	seenIDs := map[string]bool{target: true}
	seenNames := map[string]bool{target: true}

	if sym, err := p.store.GetSymbol(ctx, target); err == nil {
		if !seenIDs[sym.ID] {
			seenIDs[sym.ID] = true
			matchIDs = append(matchIDs, sym.ID)
		}
		if sym.Name != "" && !seenNames[sym.Name] {
			seenNames[sym.Name] = true
			matchNames = append(matchNames, sym.Name)
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("lookup symbol %s: %w", target, err)
	}

	if syms, err := p.store.FindSymbolsByName(ctx, target); err == nil {
		for _, sym := range syms {
			if !seenIDs[sym.ID] {
				seenIDs[sym.ID] = true
				matchIDs = append(matchIDs, sym.ID)
			}
			if sym.Name != "" && !seenNames[sym.Name] {
				seenNames[sym.Name] = true
				matchNames = append(matchNames, sym.Name)
			}
		}
	} else {
		return nil, fmt.Errorf("find symbols by name %s: %w", target, err)
	}

	// 3. Query indexed changeset_symbols via store.Store.
	seenCS := make(map[string]bool)
	history := make([]store.ChangeSet, 0)
	for _, id := range matchIDs {
		rows, err := p.store.FindChangeSetsBySymbol(ctx, id, "")
		if err != nil {
			return nil, fmt.Errorf("find changesets by symbol id %s: %w", id, err)
		}
		for _, cs := range rows {
			if !seenCS[cs.ID] {
				seenCS[cs.ID] = true
				history = append(history, cs)
			}
		}
	}
	for _, name := range matchNames {
		rows, err := p.store.FindChangeSetsBySymbol(ctx, "", name)
		if err != nil {
			return nil, fmt.Errorf("find changesets by symbol name %s: %w", name, err)
		}
		for _, cs := range rows {
			if !seenCS[cs.ID] {
				seenCS[cs.ID] = true
				history = append(history, cs)
			}
		}
	}

	return history, nil
}
