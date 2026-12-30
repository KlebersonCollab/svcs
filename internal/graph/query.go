package graph

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

const MaxQueryDepth = 10

var (
	ErrInvalidDepth       = errors.New("invalid query depth")
	ErrInvalidQueryOption = errors.New("invalid query option")
)

// QueryOptions configures subgraph traversal, projection view, and token budget.
type QueryOptions struct {
	Depth     int
	View      string
	Direction string
	EdgeKinds []store.EdgeKind
	MaxTokens int
}

// Subgraph contains the symbols and edges reachable within N hops of a target symbol.
type Subgraph struct {
	RootIDs        []string
	Symbols        []store.Symbol
	Edges          []store.Edge
	Truncated      bool `json:"truncated,omitempty"`
	OmittedSymbols int  `json:"omitted_symbols,omitempty"`
}

// IndexFile parses a source file, upserts its symbols, removes stale ones, and resolves edges.
func IndexFile(ctx context.Context, st store.Store, filePath string, src []byte) ([]store.Symbol, error) {
	parsed, err := parser.ParseFile(ctx, filePath, src)
	if err != nil {
		return nil, err
	}

	prevSymbols, err := st.ListSymbolsByFile(ctx, filePath)
	if err != nil {
		return nil, fmt.Errorf("list previous symbols: %w", err)
	}

	activeIDs := make(map[string]bool, len(parsed.Symbols))
	upserted := make([]store.Symbol, 0, len(parsed.Symbols))
	byName := make(map[string]store.Symbol, len(parsed.Symbols))

	for _, sym := range parsed.Symbols {
		saved, err := st.UpsertSymbol(ctx, sym)
		if err != nil {
			return nil, err
		}
		activeIDs[saved.ID] = true
		byName[saved.Name] = saved
		upserted = append(upserted, saved)
	}

	for _, old := range prevSymbols {
		if !activeIDs[old.ID] {
			if err := st.DeleteSymbol(ctx, old.ID); err != nil {
				return nil, fmt.Errorf("delete stale symbol %s: %w", old.ID, err)
			}
		}
	}

	for _, sym := range upserted {
		if err := st.DeleteEdgesFrom(ctx, sym.ID); err != nil {
			return nil, fmt.Errorf("clear edges for %s: %w", sym.ID, err)
		}
	}

	for _, raw := range parsed.Edges {
		fromSym, ok := byName[raw.FromName]
		if !ok || fromSym.ID == "" {
			continue
		}
		toID := ""
		if localTo, ok := byName[raw.ToName]; ok {
			toID = localTo.ID
		}
		if toID == "" {
			matches, err := st.FindSymbolsByName(ctx, raw.ToName)
			if err != nil {
				return nil, err
			}
			if len(matches) == 0 {
				continue
			}
			toID = ResolveTargetSymbolWithImports(fromSym, matches, parsed.Imports).ID
		}
		if err := st.AddEdge(ctx, store.Edge{
			FromID: fromSym.ID,
			ToID:   toID,
			Kind:   raw.Kind,
		}); err != nil {
			return nil, err
		}
	}

	return upserted, nil
}

// ResolveTargetSymbol disambiguates homonymous target symbols by file, language, directory proximity, and deterministic order.
func ResolveTargetSymbol(from store.Symbol, matches []store.Symbol) store.Symbol {
	return ResolveTargetSymbolWithImports(from, matches, nil)
}

// ResolveTargetSymbolWithImports disambiguates homonymous target symbols, boosting targets matching caller imports.
func ResolveTargetSymbolWithImports(from store.Symbol, matches []store.Symbol, imports []string) store.Symbol {
	if len(matches) == 1 {
		return matches[0]
	}
	fromDir := filepath.ToSlash(filepath.Dir(from.FilePath))
	scored := make([]store.Symbol, len(matches))
	copy(scored, matches)
	score := func(m store.Symbol) int {
		s := 0
		if m.FilePath == from.FilePath {
			s += 1000
		}
		mDir := filepath.ToSlash(filepath.Dir(m.FilePath))
		for _, imp := range imports {
			normImp := strings.Trim(filepath.ToSlash(imp), "./")
			if normImp != "" && mDir != "." && (strings.HasSuffix(normImp, "/"+mDir) || normImp == mDir || strings.Contains(normImp, mDir)) {
				s += 500
				break
			}
		}
		if m.Language != "" && m.Language == from.Language {
			s += 200
		}
		if mDir == fromDir {
			s += 100
		} else if fromDir != "." && strings.HasPrefix(mDir, fromDir+"/") {
			s += 50
		}
		return s
	}
	sort.Slice(scored, func(i, j int) bool {
		si, sj := score(scored[i]), score(scored[j])
		if si != sj {
			return si > sj
		}
		if scored[i].FilePath != scored[j].FilePath {
			return scored[i].FilePath < scored[j].FilePath
		}
		if scored[i].StartLine != scored[j].StartLine {
			return scored[i].StartLine < scored[j].StartLine
		}
		return scored[i].ID < scored[j].ID
	})
	return scored[0]
}

// Query returns the subgraph surrounding symbolOrName up to depth hops (0 <= depth <= MaxQueryDepth).
func Query(ctx context.Context, st store.Store, symbolOrName string, depth int) (Subgraph, error) {
	return QueryWithOptions(ctx, st, symbolOrName, QueryOptions{Depth: depth})
}

// QueryWithOptions returns the subgraph surrounding symbolOrName filtered by view, direction, edge kinds, and token budget.
func QueryWithOptions(ctx context.Context, st store.Store, symbolOrName string, opts QueryOptions) (Subgraph, error) {
	if opts.Depth < 0 || opts.Depth > MaxQueryDepth {
		return Subgraph{}, fmt.Errorf("%w: %d (must be 0..%d)", ErrInvalidDepth, opts.Depth, MaxQueryDepth)
	}
	view := opts.View
	if view == "" {
		view = "full"
	}
	if view != "full" && view != "skeleton" && view != "hybrid" {
		return Subgraph{}, fmt.Errorf("%w: view %q (must be full, skeleton, or hybrid)", ErrInvalidQueryOption, opts.View)
	}
	direction := opts.Direction
	if direction == "" {
		direction = "both"
	}
	if direction != "both" && direction != "incoming" && direction != "outgoing" {
		return Subgraph{}, fmt.Errorf("%w: direction %q (must be both, incoming, or outgoing)", ErrInvalidQueryOption, opts.Direction)
	}
	if opts.MaxTokens < 0 {
		return Subgraph{}, fmt.Errorf("%w: max_tokens %d must be >= 0", ErrInvalidQueryOption, opts.MaxTokens)
	}

	kindFilter := make(map[store.EdgeKind]bool, len(opts.EdgeKinds))
	for _, k := range opts.EdgeKinds {
		kindFilter[k] = true
	}

	roots, err := resolveRoots(ctx, st, symbolOrName)
	if err != nil {
		return Subgraph{}, err
	}

	type queueItem struct {
		id  string
		hop int
	}

	visited := make(map[string]bool, len(roots))
	rootSet := make(map[string]bool, len(roots))
	seenEdges := make(map[store.Edge]bool)
	var queue []queueItem
	var result Subgraph

	for _, r := range roots {
		visited[r.ID] = true
		rootSet[r.ID] = true
		result.RootIDs = append(result.RootIDs, r.ID)
		result.Symbols = append(result.Symbols, r)
		queue = append(queue, queueItem{id: r.ID, hop: 0})
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.hop >= opts.Depth {
			continue
		}

		var candidates []store.Edge
		if direction == "both" || direction == "outgoing" {
			outEdges, err := st.GetEdgesFrom(ctx, cur.id)
			if err != nil {
				return Subgraph{}, err
			}
			candidates = append(candidates, outEdges...)
		}
		if direction == "both" || direction == "incoming" {
			inEdges, err := st.GetEdgesTo(ctx, cur.id)
			if err != nil {
				return Subgraph{}, err
			}
			candidates = append(candidates, inEdges...)
		}

		for _, e := range candidates {
			if len(kindFilter) > 0 && !kindFilter[e.Kind] {
				continue
			}
			if !seenEdges[e] {
				seenEdges[e] = true
				result.Edges = append(result.Edges, e)
			}
			neighborID := e.ToID
			if neighborID == cur.id {
				neighborID = e.FromID
			}
			if !visited[neighborID] {
				sym, err := st.GetSymbol(ctx, neighborID)
				if err != nil {
					if errors.Is(err, store.ErrNotFound) {
						continue
					}
					return Subgraph{}, err
				}
				visited[neighborID] = true
				result.Symbols = append(result.Symbols, sym)
				queue = append(queue, queueItem{id: neighborID, hop: cur.hop + 1})
			}
		}
	}

	for i := range result.Symbols {
		switch view {
		case "skeleton":
			result.Symbols[i].Body = ""
		case "hybrid":
			if !rootSet[result.Symbols[i].ID] {
				result.Symbols[i].Body = ""
			}
		}
	}

	if opts.MaxTokens > 0 {
		kept := make([]store.Symbol, 0, len(result.Symbols))
		keptIDs := make(map[string]bool, len(result.Symbols))
		usedTokens := 0
		for _, sym := range result.Symbols {
			est := estimateSymbolTokens(sym)
			if !rootSet[sym.ID] && usedTokens+est > opts.MaxTokens {
				result.Truncated = true
				result.OmittedSymbols++
				continue
			}
			usedTokens += est
			kept = append(kept, sym)
			keptIDs[sym.ID] = true
		}
		result.Symbols = kept
		if result.Truncated {
			filteredEdges := make([]store.Edge, 0, len(result.Edges))
			for _, e := range result.Edges {
				if keptIDs[e.FromID] && keptIDs[e.ToID] {
					filteredEdges = append(filteredEdges, e)
				}
			}
			result.Edges = filteredEdges
		}
	}

	return result, nil
}

func estimateSymbolTokens(sym store.Symbol) int {
	chars := len(sym.ID) + len(sym.Name) + len(sym.Signature) + len(sym.FilePath) + len(sym.Body) + 40
	return (chars + 3) / 4
}

func resolveRoots(ctx context.Context, st store.Store, symbolOrName string) ([]store.Symbol, error) {
	if sym, err := st.GetSymbol(ctx, symbolOrName); err == nil {
		return []store.Symbol{sym}, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	matches, err := st.FindSymbolsByName(ctx, symbolOrName)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("%w: %s", store.ErrNotFound, symbolOrName)
	}
	return matches, nil
}
