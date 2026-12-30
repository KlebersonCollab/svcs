package namespace

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

// PatchSymbol validates newCode with Tree-sitter and updates symbolID inside the Intent Namespace overlay.
func (m *Manager) PatchSymbol(ctx context.Context, intentID, symbolID, newCode string) (store.Symbol, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return store.Symbol{}, err
	}
	existing, err := m.GetSymbol(ctx, intentID, symbolID)
	if err != nil {
		return store.Symbol{}, err
	}

	parsed, lineOffset, err := parseSymbolSnippet(ctx, existing.FilePath, existing.Language, newCode)
	if err != nil {
		return store.Symbol{}, err
	}
	if len(parsed.Symbols) == 0 {
		return store.Symbol{}, fmt.Errorf("%w: no symbol declaration found", ErrInvalidSymbolPatch)
	}

	chosen := parsed.Symbols[0]
	matched := false
	for _, s := range parsed.Symbols {
		if s.Name == existing.Name && s.Kind == existing.Kind {
			chosen = s
			matched = true
			break
		}
	}
	if !matched {
		for _, s := range parsed.Symbols {
			if s.Name == existing.Name {
				chosen = s
				break
			}
		}
	}

	updated := store.Symbol{
		ID:          existing.ID,
		Name:        chosen.Name,
		Kind:        chosen.Kind,
		Language:    existing.Language,
		FilePath:    existing.FilePath,
		Signature:   chosen.Signature,
		ContentHash: chosen.ContentHash,
		Body:        chosen.Body,
		StartLine:   chosen.StartLine - lineOffset,
		EndLine:     chosen.EndLine - lineOffset,
	}
	if updated.StartLine < 1 {
		updated.StartLine = 1
	}
	if updated.EndLine < updated.StartLine {
		updated.EndLine = updated.StartLine
	}

	edges, err := m.resolveOverlayEdges(ctx, intentID, updated, parsed.Edges)
	if err != nil {
		return store.Symbol{}, err
	}

	if baseSym, baseErr := m.base.GetSymbol(ctx, existing.ID); baseErr == nil {
		if err := m.recordBaseHash(ctx, intentID, existing.ID, baseSym.ContentHash); err != nil {
			return store.Symbol{}, err
		}
	}

	if err := m.saveOverlaySymbol(ctx, intentID, updated, edges); err != nil {
		return store.Symbol{}, err
	}
	return updated, nil
}

// AddSymbol validates code with Tree-sitter and inserts a new symbol into the Intent Namespace overlay.
func (m *Manager) AddSymbol(ctx context.Context, intentID, filePath, code string) (store.Symbol, error) {
	if _, err := m.Get(ctx, intentID); err != nil {
		return store.Symbol{}, err
	}

	lang := languageFromPath(filePath)
	parsed, lineOffset, err := parseSymbolSnippet(ctx, filePath, lang, code)
	if err != nil {
		return store.Symbol{}, err
	}
	if len(parsed.Symbols) == 0 {
		return store.Symbol{}, fmt.Errorf("%w: no symbol declaration found", ErrInvalidSymbolPatch)
	}

	chosen := parsed.Symbols[0]
	chosen.ID = store.GenerateSymbolID(chosen)
	if lineOffset > 0 {
		chosen.StartLine -= lineOffset
		chosen.EndLine -= lineOffset
		if chosen.StartLine < 1 {
			chosen.StartLine = 1
		}
		if chosen.EndLine < chosen.StartLine {
			chosen.EndLine = chosen.StartLine
		}
	}

	edges, err := m.resolveOverlayEdges(ctx, intentID, chosen, parsed.Edges)
	if err != nil {
		return store.Symbol{}, err
	}

	if err := m.saveOverlaySymbol(ctx, intentID, chosen, edges); err != nil {
		return store.Symbol{}, err
	}
	return chosen, nil
}

func parseSymbolSnippet(ctx context.Context, filePath, language, code string) (parser.ParseResult, int, error) {
	if language == "" {
		language = languageFromPath(filePath)
	}
	trimmed := strings.TrimSpace(code)
	src := code
	lineOffset := 0

	switch language {
	case "go":
		if !strings.HasPrefix(trimmed, "package ") {
			src = "package svcs_patch\n" + code
			lineOffset = 1
		}
	case "php":
		if !strings.HasPrefix(trimmed, "<?") {
			src = "<?php\n" + code
			lineOffset = 1
		}
	}

	parsed, err := parser.ParseFile(ctx, filePath, []byte(src))
	if err == nil && len(parsed.Symbols) > 0 {
		return parsed, lineOffset, nil
	}

	// Java and C# methods cannot be parsed at top-level without an enclosing class.
	if language == "java" || language == "csharp" {
		wrapped := "class SvcsPatch {\n" + code + "\n}"
		if wrappedParsed, wrapErr := parser.ParseFile(ctx, filePath, []byte(wrapped)); wrapErr == nil {
			filtered := wrappedParsed.Symbols[:0]
			for _, s := range wrappedParsed.Symbols {
				if s.Name == "SvcsPatch" && s.Kind == "class" {
					continue
				}
				filtered = append(filtered, s)
			}
			if len(filtered) > 0 {
				wrappedParsed.Symbols = filtered
				return wrappedParsed, 1, nil
			}
		}
	}

	if err != nil {
		return parser.ParseResult{}, 0, err
	}
	return parsed, lineOffset, nil
}

func languageFromPath(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".c", ".h":
		return "c"
	case ".cpp", ".cc", ".cxx", ".hpp", ".hh", ".hxx":
		return "cpp"
	case ".rs":
		return "rust"
	case ".js", ".mjs", ".cjs", ".jsx":
		return "javascript"
	case ".ts", ".mts", ".cts", ".tsx":
		return "typescript"
	case ".lua":
		return "lua"
	case ".java":
		return "java"
	case ".cs":
		return "csharp"
	case ".php":
		return "php"
	case ".rb":
		return "ruby"
	case ".sql":
		return "sql"
	case ".sh", ".bash":
		return "bash"
	default:
		return ""
	}
}

func (m *Manager) resolveOverlayEdges(ctx context.Context, intentID string, sym store.Symbol, rawEdges []parser.RawEdge) ([]store.Edge, error) {
	seen := make(map[store.Edge]bool)
	var out []store.Edge
	for _, raw := range rawEdges {
		if raw.FromName != sym.Name {
			continue
		}
		matches, err := m.FindSymbolsByName(ctx, intentID, raw.ToName)
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 {
			continue
		}
		target := pickClosestSymbol(sym, matches)
		e := store.Edge{
			FromID: sym.ID,
			ToID:   target.ID,
			Kind:   raw.Kind,
		}
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *Manager) saveOverlaySymbol(ctx context.Context, intentID string, sym store.Symbol, edges []store.Edge) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin overlay tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO namespace_symbols (intent_id, id, name, kind, language, file_path, signature, content_hash, body, start_line, end_line)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(intent_id, id) DO UPDATE SET
			name = excluded.name,
			kind = excluded.kind,
			language = excluded.language,
			file_path = excluded.file_path,
			signature = excluded.signature,
			content_hash = excluded.content_hash,
			body = excluded.body,
			start_line = excluded.start_line,
			end_line = excluded.end_line
	`, intentID, sym.ID, sym.Name, sym.Kind, sym.Language, sym.FilePath, sym.Signature, sym.ContentHash, sym.Body, sym.StartLine, sym.EndLine)
	if err != nil {
		return fmt.Errorf("upsert overlay symbol %s: %w", sym.ID, err)
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM namespace_edges WHERE intent_id = ? AND from_id = ?`,
		intentID, sym.ID,
	); err != nil {
		return fmt.Errorf("clear overlay edges for %s: %w", sym.ID, err)
	}

	for _, e := range edges {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO namespace_edges (intent_id, from_id, to_id, kind) VALUES (?, ?, ?, ?)`,
			intentID, e.FromID, e.ToID, string(e.Kind),
		); err != nil {
			return fmt.Errorf("insert overlay edge: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM namespace_deletions WHERE intent_id = ? AND symbol_id = ?`,
		intentID, sym.ID,
	); err != nil {
		return fmt.Errorf("clear tombstone for %s: %w", sym.ID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit overlay tx: %w", err)
	}
	return nil
}

func pickClosestSymbol(from store.Symbol, matches []store.Symbol) store.Symbol {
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
