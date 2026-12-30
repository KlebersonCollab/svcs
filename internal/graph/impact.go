package graph

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

// ImpactOptions configures pre-edit blast-radius analysis.
type ImpactOptions struct {
	Symbol   string
	IntentID string
	MaxDepth int
}

// ImpactReport summarizes callers, affected tests, and competing namespaces for target symbols.
type ImpactReport struct {
	TargetSymbols       []SymbolMatch `json:"target_symbols"`
	DirectCallers       []SymbolMatch `json:"direct_callers"`
	TransitiveCallers   []SymbolMatch `json:"transitive_callers"`
	AffectedTests       []SymbolMatch `json:"affected_tests"`
	CompetingNamespaces []string      `json:"competing_namespaces"`
}

// AnalyzeImpact computes direct/transitive callers, affected tests, and competing open namespaces.
func AnalyzeImpact(ctx context.Context, st store.Store, mgr *namespace.Manager, opts ImpactOptions) (ImpactReport, error) {
	if st == nil {
		return ImpactReport{}, errors.New("store is required")
	}
	if opts.Symbol == "" && opts.IntentID == "" {
		return ImpactReport{}, fmt.Errorf("%w: symbol or intent_id is required", ErrInvalidQueryOption)
	}
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 5
	}
	if maxDepth > MaxQueryDepth {
		maxDepth = MaxQueryDepth
	}

	targetMap := make(map[string]store.Symbol)
	if opts.Symbol != "" {
		roots, err := resolveRoots(ctx, st, opts.Symbol)
		if err != nil {
			return ImpactReport{}, err
		}
		for _, r := range roots {
			targetMap[r.ID] = r
		}
	}
	if opts.IntentID != "" && mgr != nil {
		overlaySyms, err := mgr.ListOverlaySymbols(ctx, opts.IntentID)
		if err != nil {
			return ImpactReport{}, err
		}
		for _, s := range overlaySyms {
			targetMap[s.ID] = s
		}
		delIDs, err := mgr.ListDeletedSymbolIDs(ctx, opts.IntentID)
		if err != nil {
			return ImpactReport{}, err
		}
		for _, id := range delIDs {
			if sym, err := st.GetSymbol(ctx, id); err == nil {
				targetMap[sym.ID] = sym
			}
		}
	}

	type queueItem struct {
		id  string
		hop int
	}

	visited := make(map[string]bool, len(targetMap))
	directMap := make(map[string]store.Symbol)
	transMap := make(map[string]store.Symbol)
	testMap := make(map[string]store.Symbol)
	var queue []queueItem

	report := ImpactReport{
		TargetSymbols:       make([]SymbolMatch, 0, len(targetMap)),
		DirectCallers:       []SymbolMatch{},
		TransitiveCallers:   []SymbolMatch{},
		AffectedTests:       []SymbolMatch{},
		CompetingNamespaces: []string{},
	}

	for _, t := range targetMap {
		visited[t.ID] = true
		report.TargetSymbols = append(report.TargetSymbols, toSymbolMatch(t))
		queue = append(queue, queueItem{id: t.ID, hop: 0})
		if isTestLikeSymbol(t) {
			testMap[t.ID] = t
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.hop >= maxDepth {
			continue
		}

		inEdges, err := st.GetEdgesTo(ctx, cur.id)
		if err != nil {
			return ImpactReport{}, err
		}
		for _, e := range inEdges {
			if e.Kind != store.EdgeCalls && e.Kind != store.EdgeVerifies && e.Kind != store.EdgeImplements {
				continue
			}
			caller, err := st.GetSymbol(ctx, e.FromID)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					continue
				}
				return ImpactReport{}, err
			}
			if e.Kind == store.EdgeVerifies || isTestLikeSymbol(caller) {
				testMap[caller.ID] = caller
			} else if !visited[caller.ID] {
				if cur.hop == 0 {
					directMap[caller.ID] = caller
				} else {
					transMap[caller.ID] = caller
				}
			}
			if !visited[caller.ID] {
				visited[caller.ID] = true
				queue = append(queue, queueItem{id: caller.ID, hop: cur.hop + 1})
			}
		}
	}

	report.DirectCallers = sortedMatches(directMap)
	report.TransitiveCallers = sortedMatches(transMap)
	report.AffectedTests = sortedMatches(testMap)
	sortMatches(report.TargetSymbols)

	if mgr != nil {
		namespaces, err := mgr.List(ctx)
		if err != nil {
			return ImpactReport{}, err
		}
		for _, ns := range namespaces {
			if ns.IntentID == opts.IntentID {
				continue
			}
			competing := false
			if syms, err := mgr.ListOverlaySymbols(ctx, ns.IntentID); err == nil {
				for _, s := range syms {
					if _, ok := targetMap[s.ID]; ok {
						competing = true
						break
					}
				}
			}
			if !competing {
				if delIDs, err := mgr.ListDeletedSymbolIDs(ctx, ns.IntentID); err == nil {
					for _, id := range delIDs {
						if _, ok := targetMap[id]; ok {
							competing = true
							break
						}
					}
				}
			}
			if competing {
				report.CompetingNamespaces = append(report.CompetingNamespaces, ns.IntentID)
			}
		}
		sort.Strings(report.CompetingNamespaces)
	}

	return report, nil
}

func isTestLikeSymbol(sym store.Symbol) bool {
	return sym.Kind == "test" || strings.HasPrefix(sym.Name, "Test") || strings.HasPrefix(sym.Name, "test_")
}

func sortedMatches(m map[string]store.Symbol) []SymbolMatch {
	out := make([]SymbolMatch, 0, len(m))
	for _, s := range m {
		out = append(out, toSymbolMatch(s))
	}
	sortMatches(out)
	return out
}

func sortMatches(out []SymbolMatch) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].FilePath != out[j].FilePath {
			return out[i].FilePath < out[j].FilePath
		}
		if out[i].StartLine != out[j].StartLine {
			return out[i].StartLine < out[j].StartLine
		}
		return out[i].ID < out[j].ID
	})
}
