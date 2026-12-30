package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/kleber/svcs/internal/store"
)

var ErrInvalidSearchOption = errors.New("invalid search option")

// SymbolMatch is a token-compact symbol summary returned by Search and AnalyzeImpact.
type SymbolMatch struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Language  string `json:"language"`
	FilePath  string `json:"file_path"`
	Signature string `json:"signature"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

// ChangeSetMatch is a compact ChangeSet intent summary returned by Search.
type ChangeSetMatch struct {
	ID        string `json:"id"`
	ParentID  string `json:"parent_id,omitempty"`
	Intent    string `json:"intent"`
	CreatedAt string `json:"created_at"`
}

// SearchOptions configures FTS5 graph search.
type SearchOptions struct {
	Query string
	Scope string
	Limit int
}

// SearchResult aggregates ranked symbol and changeset matches.
type SearchResult struct {
	Symbols    []SymbolMatch    `json:"symbols"`
	ChangeSets []ChangeSetMatch `json:"changesets"`
}

// Search queries symbols_fts and changesets_fts via store.Store.
func Search(ctx context.Context, st store.Store, opts SearchOptions) (SearchResult, error) {
	if st == nil {
		return SearchResult{}, errors.New("store is required")
	}
	if opts.Query == "" {
		return SearchResult{}, fmt.Errorf("%w: query is required", ErrInvalidSearchOption)
	}
	scope := opts.Scope
	if scope == "" {
		scope = "all"
	}
	if scope != "all" && scope != "symbols" && scope != "changesets" {
		return SearchResult{}, fmt.Errorf("%w: invalid scope %q", ErrInvalidSearchOption, opts.Scope)
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 20
	}

	res := SearchResult{
		Symbols:    []SymbolMatch{},
		ChangeSets: []ChangeSetMatch{},
	}

	if scope == "all" || scope == "symbols" {
		syms, err := st.SearchSymbols(ctx, opts.Query, limit)
		if err != nil {
			return SearchResult{}, err
		}
		for _, s := range syms {
			res.Symbols = append(res.Symbols, toSymbolMatch(s))
		}
	}

	if scope == "all" || scope == "changesets" {
		css, err := st.SearchChangeSets(ctx, opts.Query, limit)
		if err != nil {
			return SearchResult{}, err
		}
		for _, cs := range css {
			res.ChangeSets = append(res.ChangeSets, ChangeSetMatch{
				ID:        cs.ID,
				ParentID:  cs.ParentID,
				Intent:    cs.Intent,
				CreatedAt: cs.CreatedAt,
			})
		}
	}

	return res, nil
}

func toSymbolMatch(s store.Symbol) SymbolMatch {
	return SymbolMatch{
		ID:        s.ID,
		Name:      s.Name,
		Kind:      s.Kind,
		Language:  s.Language,
		FilePath:  s.FilePath,
		Signature: s.Signature,
		StartLine: s.StartLine,
		EndLine:   s.EndLine,
	}
}
