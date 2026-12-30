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

var ErrInvalidDepth = errors.New("invalid query depth")

// Subgraph contains the symbols and edges reachable within N hops of a target symbol.
type Subgraph struct {
	RootIDs []string
	Symbols []store.Symbol
	Edges   []store.Edge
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
			toID = ResolveTargetSymbol(fromSym, matches).ID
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
		if m.Language != "" && m.Language == from.Language {
			s += 200
		}
		mDir := filepath.ToSlash(filepath.Dir(m.FilePath))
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
	if depth < 0 || depth > MaxQueryDepth {
		return Subgraph{}, fmt.Errorf("%w: %d (must be 0..%d)", ErrInvalidDepth, depth, MaxQueryDepth)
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
	seenEdges := make(map[store.Edge]bool)
	var queue []queueItem
	var result Subgraph

	for _, r := range roots {
		visited[r.ID] = true
		result.RootIDs = append(result.RootIDs, r.ID)
		result.Symbols = append(result.Symbols, r)
		queue = append(queue, queueItem{id: r.ID, hop: 0})
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.hop >= depth {
			continue
		}

		outEdges, err := st.GetEdgesFrom(ctx, cur.id)
		if err != nil {
			return Subgraph{}, err
		}
		inEdges, err := st.GetEdgesTo(ctx, cur.id)
		if err != nil {
			return Subgraph{}, err
		}

		for _, e := range append(outEdges, inEdges...) {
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

	return result, nil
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
