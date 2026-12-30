package merge

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

var ErrSymbolCollision = errors.New("symbol collision")

// SymbolCollision records a conflicting edit to the same Symbol ID across two namespaces.
type SymbolCollision struct {
	SymbolID   string
	SymbolName string
	FilePath   string
	HashA      string
	HashB      string
}

// SimulateResult captures the outcome of merging two Intent Namespaces.
type SimulateResult struct {
	Conflict          bool
	SymbolCollisions  []SymbolCollision
	ContractConflicts []ContractConflict
	CombinedSymbols   []store.Symbol
	CombinedEdges     []store.Edge
}

// Simulate performs a dry-run semantic merge of nsA and nsB using Optimistic Contract Locking.
func Simulate(ctx context.Context, mgr *namespace.Manager, nsA, nsB string) (SimulateResult, error) {
	if mgr == nil {
		return SimulateResult{}, errors.New("namespace manager is required")
	}

	symsA, err := mgr.ListOverlaySymbols(ctx, nsA)
	if err != nil {
		return SimulateResult{}, err
	}
	symsB, err := mgr.ListOverlaySymbols(ctx, nsB)
	if err != nil {
		return SimulateResult{}, err
	}
	edgesA, err := mgr.ListOverlayEdges(ctx, nsA)
	if err != nil {
		return SimulateResult{}, err
	}
	edgesB, err := mgr.ListOverlayEdges(ctx, nsB)
	if err != nil {
		return SimulateResult{}, err
	}
	delA, err := mgr.ListDeletedSymbolIDs(ctx, nsA)
	if err != nil {
		return SimulateResult{}, err
	}
	delB, err := mgr.ListDeletedSymbolIDs(ctx, nsB)
	if err != nil {
		return SimulateResult{}, err
	}

	var res SimulateResult
	mapA := make(map[string]store.Symbol, len(symsA))
	delMapA := make(map[string]bool, len(delA))
	delMapB := make(map[string]bool, len(delB))
	for _, id := range delA {
		delMapA[id] = true
	}
	for _, id := range delB {
		delMapB[id] = true
	}
	combined := make(map[string]store.Symbol, len(symsA)+len(symsB))

	for _, s := range symsA {
		mapA[s.ID] = s
		combined[s.ID] = s
		if delMapB[s.ID] {
			res.SymbolCollisions = append(res.SymbolCollisions, SymbolCollision{
				SymbolID:   s.ID,
				SymbolName: s.Name,
				FilePath:   s.FilePath,
				HashA:      s.ContentHash,
				HashB:      "deleted",
			})
		}
	}

	for _, sB := range symsB {
		if delMapA[sB.ID] {
			res.SymbolCollisions = append(res.SymbolCollisions, SymbolCollision{
				SymbolID:   sB.ID,
				SymbolName: sB.Name,
				FilePath:   sB.FilePath,
				HashA:      "deleted",
				HashB:      sB.ContentHash,
			})
			continue
		}
		if sA, exists := mapA[sB.ID]; exists {
			if sA.ContentHash != sB.ContentHash || normalizeWhitespace(sA.Body) != normalizeWhitespace(sB.Body) {
				res.SymbolCollisions = append(res.SymbolCollisions, SymbolCollision{
					SymbolID:   sB.ID,
					SymbolName: sB.Name,
					FilePath:   sB.FilePath,
					HashA:      sA.ContentHash,
					HashB:      sB.ContentHash,
				})
			}
			continue
		}
		combined[sB.ID] = sB
	}

	edgeSet := make(map[store.Edge]bool)
	for _, e := range append(edgesA, edgesB...) {
		if !edgeSet[e] {
			edgeSet[e] = true
			res.CombinedEdges = append(res.CombinedEdges, e)
		}
	}

	for _, sym := range combined {
		res.CombinedSymbols = append(res.CombinedSymbols, sym)
	}
	sort.Slice(res.CombinedSymbols, func(i, j int) bool {
		return res.CombinedSymbols[i].ID < res.CombinedSymbols[j].ID
	})

	// Check Contract Conflicts for any symbol whose Signature changed relative to baseStore.
	base := mgr.BaseStore()
	for _, modified := range res.CombinedSymbols {
		baseSym, err := base.GetSymbol(ctx, modified.ID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue // Newly added symbol, no prior contract to break.
			}
			return SimulateResult{}, err
		}
		if SignaturesCompatible(baseSym.Signature, modified.Signature) {
			continue
		}

		// Collect all effective incoming edges to modified.ID in the merged state.
		incoming, err := collectMergedIncomingEdges(ctx, base, combined, res.CombinedEdges, modified.ID)
		if err != nil {
			return SimulateResult{}, err
		}

		for _, edge := range incoming {
			if edge.Kind != store.EdgeCalls && edge.Kind != store.EdgeImplements && edge.Kind != store.EdgeVerifies {
				continue
			}
			caller, ok := combined[edge.FromID]
			if !ok {
				caller, err = base.GetSymbol(ctx, edge.FromID)
				if err != nil {
					if errors.Is(err, store.ErrNotFound) {
						continue
					}
					return SimulateResult{}, err
				}
			}
			if conflict := CheckCallerContract(caller, baseSym.Signature, modified); conflict != nil {
				res.ContractConflicts = append(res.ContractConflicts, *conflict)
			}
		}
	}

	res.Conflict = len(res.SymbolCollisions) > 0 || len(res.ContractConflicts) > 0
	if len(res.SymbolCollisions) > 0 {
		return res, fmt.Errorf("%w: %d symbol collision(s)", ErrSymbolCollision, len(res.SymbolCollisions))
	}
	if len(res.ContractConflicts) > 0 {
		return res, fmt.Errorf("%w: %d contract conflict(s)", ErrContractConflict, len(res.ContractConflicts))
	}
	return res, nil
}

func collectMergedIncomingEdges(ctx context.Context, base store.Store, combined map[string]store.Symbol, combinedEdges []store.Edge, targetID string) ([]store.Edge, error) {
	seen := make(map[store.Edge]bool)
	var out []store.Edge

	for _, e := range combinedEdges {
		if e.ToID == targetID && !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}

	baseIncoming, err := base.GetEdgesTo(ctx, targetID)
	if err != nil {
		return nil, err
	}
	for _, e := range baseIncoming {
		// If the caller was modified in either namespace, its overlay edges already replaced its base edges.
		if _, overridden := combined[e.FromID]; overridden {
			continue
		}
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out, nil
}
