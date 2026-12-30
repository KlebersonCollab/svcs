package graph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

var (
	ErrMissingIntent            = errors.New("missing intent / constraint")
	ErrEmptySemanticDiff        = errors.New("empty semantic diff")
	ErrMissingVerificationProof = errors.New("missing verification proof")
	ErrVerificationFailed       = errors.New("verification proof failed")
	ErrBaseDrift                = errors.New("base drift detected")
)

// SymbolDiff captures the structural AST/signature delta for a single Symbol.
type SymbolDiff struct {
	SymbolID          string `json:"symbol_id"`
	Name              string `json:"name"`
	Kind              string `json:"kind"`
	FilePath          string `json:"file_path"`
	ChangeType        string `json:"change_type"`
	BeforeSignature   string `json:"before_signature,omitempty"`
	AfterSignature    string `json:"after_signature"`
	SignatureChanged  bool   `json:"signature_changed"`
	BeforeContentHash string `json:"before_content_hash,omitempty"`
	AfterContentHash  string `json:"after_content_hash"`
	Summary           string `json:"summary"`
}

// SemanticDiff aggregates all symbol-level AST deltas for an Intent Namespace.
type SemanticDiff struct {
	IntentID string       `json:"intent_id"`
	Changes  []SymbolDiff `json:"changes"`
}

// ChangeSetOptions configures 3-block ChangeSet construction and validation.
type ChangeSetOptions struct {
	ParentID           string
	Intent             string
	VerificationProof  string
	AllowUnverified    bool
	RequireOverlayHash bool
	CheckBaseDrift     bool
	CreatedAt          string
}

// ComputeSemanticDiff compares overlay symbols in intentID against the base store.
func ComputeSemanticDiff(ctx context.Context, mgr *namespace.Manager, intentID string) (SemanticDiff, error) {
	if mgr == nil {
		return SemanticDiff{}, errors.New("namespace manager is required")
	}

	overlaySyms, err := mgr.ListOverlaySymbols(ctx, intentID)
	if err != nil {
		return SemanticDiff{}, err
	}

	base := mgr.BaseStore()
	diff := SemanticDiff{
		IntentID: intentID,
		Changes:  make([]SymbolDiff, 0, len(overlaySyms)),
	}

	for _, after := range overlaySyms {
		before, err := base.GetSymbol(ctx, after.ID)
		if errors.Is(err, store.ErrNotFound) {
			diff.Changes = append(diff.Changes, SymbolDiff{
				SymbolID:         after.ID,
				Name:             after.Name,
				Kind:             after.Kind,
				FilePath:         after.FilePath,
				ChangeType:       "added",
				AfterSignature:   after.Signature,
				AfterContentHash: after.ContentHash,
				Summary:          fmt.Sprintf("added %s %s in %s", after.Kind, after.Name, after.FilePath),
			})
			continue
		}
		if err != nil {
			return SemanticDiff{}, fmt.Errorf("lookup base symbol %s: %w", after.ID, err)
		}

		if before.ContentHash == after.ContentHash && before.Signature == after.Signature && before.Body == after.Body {
			continue
		}

		sigChanged := before.Signature != after.Signature
		summary := fmt.Sprintf("modified %s %s (signature unchanged)", after.Kind, after.Name)
		if sigChanged {
			summary = fmt.Sprintf("modified %s %s (signature changed: %s -> %s)", after.Kind, after.Name, before.Signature, after.Signature)
		}

		diff.Changes = append(diff.Changes, SymbolDiff{
			SymbolID:          after.ID,
			Name:              after.Name,
			Kind:              after.Kind,
			FilePath:          after.FilePath,
			ChangeType:        "modified",
			BeforeSignature:   before.Signature,
			AfterSignature:    after.Signature,
			SignatureChanged:  sigChanged,
			BeforeContentHash: before.ContentHash,
			AfterContentHash:  after.ContentHash,
			Summary:           summary,
		})
	}

	deletedIDs, err := mgr.ListDeletedSymbolIDs(ctx, intentID)
	if err != nil {
		return SemanticDiff{}, err
	}
	for _, id := range deletedIDs {
		before, err := base.GetSymbol(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return SemanticDiff{}, fmt.Errorf("lookup deleted base symbol %s: %w", id, err)
		}
		diff.Changes = append(diff.Changes, SymbolDiff{
			SymbolID:          before.ID,
			Name:              before.Name,
			Kind:              before.Kind,
			FilePath:          before.FilePath,
			ChangeType:        "deleted",
			BeforeSignature:   before.Signature,
			AfterSignature:    "",
			SignatureChanged:  true,
			BeforeContentHash: before.ContentHash,
			AfterContentHash:  "",
			Summary:           fmt.Sprintf("deleted %s %s in %s", before.Kind, before.Name, before.FilePath),
		})
	}

	return diff, nil
}

// BuildChangeSet constructs and validates a 3-block ChangeSet from an Intent Namespace.
func BuildChangeSet(ctx context.Context, mgr *namespace.Manager, intentID string, opts ChangeSetOptions) (store.ChangeSet, error) {
	intent := strings.TrimSpace(opts.Intent)
	if intent == "" {
		return store.ChangeSet{}, ErrMissingIntent
	}

	diff, err := ComputeSemanticDiff(ctx, mgr, intentID)
	if err != nil {
		return store.ChangeSet{}, err
	}
	if len(diff.Changes) == 0 {
		return store.ChangeSet{}, ErrEmptySemanticDiff
	}

	proof := strings.TrimSpace(opts.VerificationProof)
	if proof == "" {
		if !opts.AllowUnverified {
			return store.ChangeSet{}, ErrMissingVerificationProof
		}
		proof = `{"exit_code":0,"unverified":true}`
	} else if !opts.AllowUnverified {
		expectedOverlayHash, err := mgr.ComputeOverlayHash(ctx, intentID)
		if err != nil {
			return store.ChangeSet{}, err
		}
		if err := validateVerificationProof(proof, expectedOverlayHash, opts.RequireOverlayHash); err != nil {
			return store.ChangeSet{}, err
		}
	}

	diffBytes, err := json.Marshal(diff)
	if err != nil {
		return store.ChangeSet{}, fmt.Errorf("marshal semantic diff: %w", err)
	}

	createdAt := opts.CreatedAt
	if createdAt == "" {
		createdAt = time.Now().UTC().Format(time.RFC3339Nano)
	}

	h := sha256.Sum256([]byte(opts.ParentID + "\n" + intent + "\n" + string(diffBytes) + "\n" + proof + "\n" + createdAt))
	csID := "cs_" + hex.EncodeToString(h[:8])

	return store.ChangeSet{
		ID:                csID,
		ParentID:          opts.ParentID,
		Intent:            intent,
		SemanticDiff:      string(diffBytes),
		VerificationProof: proof,
		CreatedAt:         createdAt,
	}, nil
}

// CommitChangeSet validates, saves the ChangeSet, and applies overlay symbols/edges to the base store.
func CommitChangeSet(ctx context.Context, mgr *namespace.Manager, intentID string, opts ChangeSetOptions) (store.ChangeSet, error) {
	if opts.CheckBaseDrift {
		drifts, err := mgr.DetectBaseDrift(ctx, intentID)
		if err != nil {
			return store.ChangeSet{}, err
		}
		if len(drifts) > 0 {
			return store.ChangeSet{}, fmt.Errorf("%w: %d symbol(s) modified in base since fork (run namespace_rebase)", ErrBaseDrift, len(drifts))
		}
	}

	cs, err := BuildChangeSet(ctx, mgr, intentID, opts)
	if err != nil {
		return store.ChangeSet{}, err
	}

	overlaySyms, err := mgr.ListOverlaySymbols(ctx, intentID)
	if err != nil {
		return store.ChangeSet{}, err
	}
	overlayEdges, err := mgr.ListOverlayEdges(ctx, intentID)
	if err != nil {
		return store.ChangeSet{}, err
	}
	deletedIDs, err := mgr.ListDeletedSymbolIDs(ctx, intentID)
	if err != nil {
		return store.ChangeSet{}, err
	}

	base := mgr.BaseStore()
	applyAll := func(target store.Store) error {
		for _, id := range deletedIDs {
			if err := target.DeleteEdgesFrom(ctx, id); err != nil {
				return fmt.Errorf("clear edges for deleted %s: %w", id, err)
			}
			if err := target.DeleteSymbol(ctx, id); err != nil && !errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("delete symbol %s: %w", id, err)
			}
		}
		for _, sym := range overlaySyms {
			if _, err := target.UpsertSymbol(ctx, sym); err != nil {
				return fmt.Errorf("apply symbol %s: %w", sym.ID, err)
			}
			if err := target.DeleteEdgesFrom(ctx, sym.ID); err != nil {
				return fmt.Errorf("clear edges for %s: %w", sym.ID, err)
			}
		}
		for _, edge := range overlayEdges {
			if err := target.AddEdge(ctx, edge); err != nil {
				return fmt.Errorf("apply edge %s->%s: %w", edge.FromID, edge.ToID, err)
			}
		}
		if err := target.SaveChangeSet(ctx, cs); err != nil {
			return err
		}
		for _, sym := range overlaySyms {
			if err := target.SaveSymbolSnapshot(ctx, cs.ID, sym); err != nil {
				return err
			}
		}
		return nil
	}

	if txRunner, ok := base.(interface {
		WithTx(context.Context, func(store.Store) error) error
	}); ok {
		if err := txRunner.WithTx(ctx, applyAll); err != nil {
			return store.ChangeSet{}, err
		}
	} else {
		if err := applyAll(base); err != nil {
			return store.ChangeSet{}, err
		}
	}
	if err := mgr.Discard(ctx, intentID); err != nil && !errors.Is(err, namespace.ErrNamespaceNotFound) {
		return store.ChangeSet{}, fmt.Errorf("discard committed namespace %s: %w", intentID, err)
	}
	return cs, nil
}

func validateVerificationProof(proof, expectedOverlayHash string, requireOverlayHash bool) error {
	var parsedProof struct {
		ExitCode    *int   `json:"exit_code"`
		OverlayHash string `json:"overlay_hash"`
	}
	if err := json.Unmarshal([]byte(proof), &parsedProof); err == nil {
		if parsedProof.ExitCode == nil {
			return fmt.Errorf("%w: missing exit_code", ErrVerificationFailed)
		}
		if *parsedProof.ExitCode != 0 {
			return fmt.Errorf("%w: exit_code=%d", ErrVerificationFailed, *parsedProof.ExitCode)
		}
		if requireOverlayHash && parsedProof.OverlayHash == "" {
			return fmt.Errorf("%w: missing overlay_hash", ErrVerificationFailed)
		}
		if parsedProof.OverlayHash != "" && expectedOverlayHash != "" && parsedProof.OverlayHash != expectedOverlayHash {
			return fmt.Errorf("%w: overlay_hash mismatch (got %s, want %s)", ErrVerificationFailed, parsedProof.OverlayHash, expectedOverlayHash)
		}
		return nil
	}

	if requireOverlayHash {
		return fmt.Errorf("%w: JSON proof with overlay_hash required", ErrVerificationFailed)
	}

	for _, tok := range strings.FieldsFunc(proof, func(r rune) bool {
		return r == ';' || r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		if tok == "exit_code=0" {
			return nil
		}
	}
	return fmt.Errorf("%w: invalid verification proof", ErrVerificationFailed)
}
