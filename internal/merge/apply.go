package merge

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

// ApplyResult summarizes a materialized merge into target_ns.
type ApplyResult struct {
	TargetNamespace  string         `json:"target_namespace"`
	CombinedSymbols  []store.Symbol `json:"combined_symbols"`
	CombinedEdges    []store.Edge   `json:"combined_edges"`
	DeletedSymbolIDs []string       `json:"deleted_symbol_ids"`
}

// Apply runs merge.Simulate and, if conflict-free, materializes the combined overlay into targetNS.
func Apply(ctx context.Context, mgr *namespace.Manager, nsA, nsB, targetNS string) (ApplyResult, error) {
	if mgr == nil {
		return ApplyResult{}, errors.New("namespace manager is required")
	}
	sim, err := Simulate(ctx, mgr, nsA, nsB)
	if err != nil {
		return ApplyResult{}, err
	}

	if targetNS == "" {
		targetNS = nsA + "__" + nsB
	}
	nsAMeta, err := mgr.Get(ctx, nsA)
	if err != nil {
		return ApplyResult{}, err
	}

	delA, err := mgr.ListDeletedSymbolIDs(ctx, nsA)
	if err != nil {
		return ApplyResult{}, err
	}
	delB, err := mgr.ListDeletedSymbolIDs(ctx, nsB)
	if err != nil {
		return ApplyResult{}, err
	}
	delSet := make(map[string]bool)
	var deletedIDs []string
	for _, id := range append(delA, delB...) {
		if !delSet[id] {
			delSet[id] = true
			deletedIDs = append(deletedIDs, id)
		}
	}
	sort.Strings(deletedIDs)

	if _, err := mgr.Fork(ctx, targetNS, nsAMeta.BaseChangeSetID); err != nil {
		return ApplyResult{}, fmt.Errorf("fork target namespace %s: %w", targetNS, err)
	}
	if err := mgr.ApplyMergedState(ctx, targetNS, sim.CombinedSymbols, sim.CombinedEdges, deletedIDs); err != nil {
		_ = mgr.Discard(ctx, targetNS)
		return ApplyResult{}, err
	}

	return ApplyResult{
		TargetNamespace:  targetNS,
		CombinedSymbols:  sim.CombinedSymbols,
		CombinedEdges:    sim.CombinedEdges,
		DeletedSymbolIDs: deletedIDs,
	}, nil
}
