package graph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kleber/svcs/internal/store"
)

// HistoryEntry represents a historical ChangeSet that touched a queried symbol.
type HistoryEntry struct {
	ChangeSetID       string
	ParentID          string
	Intent            string
	CreatedAt         string
	VerificationProof string
	SymbolDiffs       []SymbolDiff
}

// Why walks the ChangeSet lineage backwards from headChangeSetID and returns entries affecting symbolID.
func Why(ctx context.Context, st store.Store, headChangeSetID, symbolID string) ([]HistoryEntry, error) {
	if st == nil {
		return nil, errors.New("store is required")
	}
	if headChangeSetID == "" || symbolID == "" {
		return nil, nil
	}

	visited := make(map[string]bool)
	var entries []HistoryEntry
	curID := headChangeSetID

	for curID != "" && !visited[curID] {
		visited[curID] = true

		cs, err := st.GetChangeSet(ctx, curID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) && curID != headChangeSetID {
				break
			}
			return nil, fmt.Errorf("get changeset %s: %w", curID, err)
		}

		var diff SemanticDiff
		if cs.SemanticDiff != "" {
			if err := json.Unmarshal([]byte(cs.SemanticDiff), &diff); err != nil {
				return nil, fmt.Errorf("unmarshal semantic diff for %s: %w", cs.ID, err)
			}
		}

		var matched []SymbolDiff
		for _, c := range diff.Changes {
			if c.SymbolID == symbolID || c.Name == symbolID {
				matched = append(matched, c)
			}
		}

		if len(matched) > 0 {
			entries = append(entries, HistoryEntry{
				ChangeSetID:       cs.ID,
				ParentID:          cs.ParentID,
				Intent:            cs.Intent,
				CreatedAt:         cs.CreatedAt,
				VerificationProof: cs.VerificationProof,
				SymbolDiffs:       matched,
			})
		}

		curID = cs.ParentID
	}

	return entries, nil
}
