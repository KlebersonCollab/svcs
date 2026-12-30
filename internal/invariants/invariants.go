package invariants

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

var ErrInvariantViolation = errors.New("architectural invariant violation")

// ForbiddenEdgeRule forbids edges matching from/to path prefixes and kind.
type ForbiddenEdgeRule struct {
	FromPathPrefix string `json:"from_path_prefix"`
	ToPathPrefix   string `json:"to_path_prefix"`
	Kind           string `json:"kind"`
	Message        string `json:"message"`
}

// ProtectedSignatureRule forbids signature changes on matching symbols.
type ProtectedSignatureRule struct {
	SymbolName     string `json:"symbol_name"`
	FilePathPrefix string `json:"file_path_prefix"`
	Message        string `json:"message"`
}

// Config represents .svcs/invariants.json.
type Config struct {
	ForbiddenEdges       []ForbiddenEdgeRule      `json:"forbidden_edges"`
	ProtectedSignatures  []ProtectedSignatureRule `json:"protected_signatures"`
	RequireTestForExport bool                     `json:"require_test_for_exported"`
}

// Violation describes a single architectural invariant breach.
type Violation struct {
	Rule    string `json:"rule"`
	Symbol  string `json:"symbol"`
	Message string `json:"message"`
}

// Load reads .svcs/invariants.json from sourceDir. If absent, returns empty Config and nil error.
func Load(sourceDir string) (Config, bool, error) {
	if sourceDir == "" {
		return Config{}, false, nil
	}
	path := filepath.Join(sourceDir, ".svcs", "invariants.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, false, nil
		}
		return Config{}, false, fmt.Errorf("read invariants.json: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, false, fmt.Errorf("parse invariants.json: %w", err)
	}
	return cfg, true, nil
}

// CheckNamespace evaluates .svcs/invariants.json rules against all overlay changes in intentID.
func CheckNamespace(ctx context.Context, mgr *namespace.Manager, intentID, sourceDir string) ([]Violation, error) {
	cfg, exists, err := Load(sourceDir)
	if err != nil || !exists {
		return nil, err
	}
	if mgr == nil {
		return nil, errors.New("namespace manager is required")
	}

	overlaySyms, err := mgr.ListOverlaySymbols(ctx, intentID)
	if err != nil {
		return nil, err
	}
	overlayEdges, err := mgr.ListOverlayEdges(ctx, intentID)
	if err != nil {
		return nil, err
	}

	var violations []Violation
	base := mgr.BaseStore()

	// 1. Forbidden edge rules.
	if len(cfg.ForbiddenEdges) > 0 {
		for _, e := range overlayEdges {
			fromSym, err := mgr.GetSymbol(ctx, intentID, e.FromID)
			if err != nil {
				continue
			}
			toSym, err := mgr.GetSymbol(ctx, intentID, e.ToID)
			if err != nil {
				continue
			}
			fromPath := filepath.ToSlash(fromSym.FilePath)
			toPath := filepath.ToSlash(toSym.FilePath)
			for _, rule := range cfg.ForbiddenEdges {
				if rule.Kind != "" && string(e.Kind) != rule.Kind {
					continue
				}
				if strings.HasPrefix(fromPath, rule.FromPathPrefix) && strings.HasPrefix(toPath, rule.ToPathPrefix) {
					msg := rule.Message
					if msg == "" {
						msg = fmt.Sprintf("forbidden %s edge from %s (%s) to %s (%s)", e.Kind, fromSym.Name, fromPath, toSym.Name, toPath)
					}
					violations = append(violations, Violation{
						Rule:    "forbidden_edges",
						Symbol:  fromSym.Name,
						Message: msg,
					})
				}
			}
		}
	}

	// 2. Protected signature rules.
	if len(cfg.ProtectedSignatures) > 0 {
		for _, sym := range overlaySyms {
			before, err := base.GetSymbol(ctx, sym.ID)
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if normalizeSig(before.Signature) == normalizeSig(sym.Signature) {
				continue
			}
			symPath := filepath.ToSlash(sym.FilePath)
			for _, rule := range cfg.ProtectedSignatures {
				if rule.SymbolName != "" && rule.SymbolName != sym.Name {
					continue
				}
				if rule.FilePathPrefix != "" && !strings.HasPrefix(symPath, rule.FilePathPrefix) {
					continue
				}
				msg := rule.Message
				if msg == "" {
					msg = fmt.Sprintf("protected signature modified on %s (%s -> %s)", sym.Name, before.Signature, sym.Signature)
				}
				violations = append(violations, Violation{
					Rule:    "protected_signatures",
					Symbol:  sym.Name,
					Message: msg,
				})
			}
		}
	}

	// 3. Require test coverage for modified exported symbols.
	if cfg.RequireTestForExport {
		for _, sym := range overlaySyms {
			if sym.Kind == "test" || !isExportedName(sym.Name) {
				continue
			}
			inEdges, err := mgr.EffectiveEdgesTo(ctx, intentID, sym.ID)
			if err != nil {
				return nil, err
			}
			hasTest := false
			for _, e := range inEdges {
				if e.Kind == store.EdgeVerifies {
					hasTest = true
					break
				}
			}
			if !hasTest {
				violations = append(violations, Violation{
					Rule:    "require_test_for_exported",
					Symbol:  sym.Name,
					Message: fmt.Sprintf("exported symbol %s has no incoming verifies edge", sym.Name),
				})
			}
		}
	}

	return violations, nil
}

func normalizeSig(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func isExportedName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		return unicode.IsUpper(r)
	}
	return false
}
