package bridge

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/ignore"
	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

// SyncOptions configures svcs sync behavior.
type SyncOptions struct {
	AllowUnverified bool
}

// SyncResult summarizes bidirectional Git synchronization.
type SyncResult struct {
	ReindexedFiles      int
	CommittedChangeSets int
	HeadSHA             string
}

// Sync ingests any external Git HEAD advances into the AST Graph and projects verified SVCS ChangeSets to Git commits.
func Sync(ctx context.Context, repoDir string, opts SyncOptions) (SyncResult, error) {
	if !isGitRepo(repoDir) {
		return SyncResult{}, ErrNotAGitRepo
	}

	status, err := gitOutput(repoDir, "status", "--porcelain")
	if err != nil {
		return SyncResult{}, err
	}
	if status != "" {
		return SyncResult{}, ErrDirtyWorktree
	}

	state, err := loadBridgeState(repoDir)
	if err != nil {
		return SyncResult{}, fmt.Errorf("load bridge state (run svcs init first): %w", err)
	}

	headSHA, err := gitOutput(repoDir, "rev-parse", "HEAD")
	if err != nil {
		return SyncResult{}, err
	}

	dbPath := filepath.Join(repoDir, ".svcs", "svcs.db")
	st, err := store.OpenSQLite(ctx, dbPath)
	if err != nil {
		return SyncResult{}, err
	}
	defer st.Close()

	res := SyncResult{HeadSHA: headSHA}

	if state.LastSyncedSHA != "" && headSHA != state.LastSyncedSHA {
		changed, err := gitDiffFiles(repoDir, state.LastSyncedSHA, headSHA)
		if err != nil {
			return SyncResult{}, err
		}
		for _, rel := range changed {
			full := filepath.Join(repoDir, filepath.FromSlash(rel))
			src, err := os.ReadFile(full)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					pruned, pruneErr := pruneDeletedFile(ctx, st, rel)
					if pruneErr != nil {
						return SyncResult{}, fmt.Errorf("prune %s: %w", rel, pruneErr)
					}
					if pruned {
						res.ReindexedFiles++
					}
					continue
				}
				continue
			}
			if _, err := graph.IndexFile(ctx, st, rel, src); err != nil {
				if errors.Is(err, parser.ErrUnsupportedLanguage) {
					continue
				}
				return SyncResult{}, fmt.Errorf("reindex %s: %w", rel, err)
			}
			res.ReindexedFiles++
		}
		revListOut, err := gitOutput(repoDir, "rev-list", "--reverse", state.LastSyncedSHA+".."+headSHA)
		if err != nil {
			return SyncResult{}, err
		}
		if revListOut != "" {
			for _, line := range strings.Split(revListOut, "\n") {
				sha := strings.TrimSpace(line)
				if sha == "" {
					continue
				}
				if _, err := ingestGitCommitChangeSet(ctx, st, repoDir, sha); err != nil {
					return SyncResult{}, fmt.Errorf("ingest git commit %s: %w", sha, err)
				}
			}
		}
		state.LastSyncedSHA = headSHA
	}

	pendingCS, err := loadPendingChangeSets(ctx, dbPath, state.LastChangeSetID)
	if err != nil {
		return SyncResult{}, err
	}

	for _, cs := range pendingCS {
		if !opts.AllowUnverified && !isProofVerified(cs.VerificationProof) {
			return SyncResult{}, fmt.Errorf("%w: %s", ErrUnverifiedSync, cs.ID)
		}

		if err := renderStoreFilesToDisk(ctx, st, dbPath, repoDir, cs.SemanticDiff); err != nil {
			return SyncResult{}, err
		}
		if err := removeDeletedDiffFiles(ctx, st, cs.SemanticDiff, repoDir); err != nil {
			return SyncResult{}, err
		}

		if _, err := gitOutput(repoDir, "add", "-A"); err != nil {
			return SyncResult{}, err
		}
		diffStatus, err := gitOutput(repoDir, "status", "--porcelain")
		if err != nil {
			return SyncResult{}, err
		}
		if diffStatus != "" {
			msg := formatGitCommitMessage(cs)
			if _, err := gitOutput(repoDir, "commit", "-m", msg); err != nil {
				return SyncResult{}, err
			}
			res.CommittedChangeSets++
			newSHA, err := gitOutput(repoDir, "rev-parse", "HEAD")
			if err == nil {
				state.LastSyncedSHA = newSHA
				res.HeadSHA = newSHA
			}
		}
		state.LastChangeSetID = cs.ID
	}

	if err := saveBridgeState(repoDir, state); err != nil {
		return SyncResult{}, err
	}
	return res, nil
}

func gitDiffFiles(repoDir, oldSHA, newSHA string) ([]string, error) {
	matcher, err := ignore.LoadFromDir(repoDir)
	if err != nil {
		return nil, fmt.Errorf("load ignore rules: %w", err)
	}
	out, err := gitOutput(repoDir, "diff", "--name-only", oldSHA, newSHA)
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		slashRel := filepath.ToSlash(line)
		if !matcher.Match(slashRel, false) {
			files = append(files, slashRel)
		}
	}
	return files, nil
}

func loadPendingChangeSets(ctx context.Context, dbPath, lastSyncedID string) ([]store.ChangeSet, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `
		SELECT id, parent_id, intent, semantic_diff, verification_proof, created_at
		FROM changesets
		WHERE id NOT LIKE 'git-%'
		ORDER BY rowid ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var all []store.ChangeSet
	for rows.Next() {
		var cs store.ChangeSet
		if err := rows.Scan(&cs.ID, &cs.ParentID, &cs.Intent, &cs.SemanticDiff, &cs.VerificationProof, &cs.CreatedAt); err != nil {
			return nil, err
		}
		all = append(all, cs)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if lastSyncedID == "" {
		return all, nil
	}
	for i, cs := range all {
		if cs.ID == lastSyncedID {
			return all[i+1:], nil
		}
	}
	return all, nil
}

func isProofVerified(proof string) bool {
	trimmed := strings.TrimSpace(proof)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "{") {
		var payload struct {
			ExitCode *int `json:"exit_code"`
		}
		if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
			return false
		}
		return payload.ExitCode != nil && *payload.ExitCode == 0
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ';' || r == ',' || unicode.IsSpace(r)
	})
	for _, tok := range tokens {
		if tok == "exit_code=0" {
			return true
		}
	}
	return false
}

func renderStoreFilesToDisk(ctx context.Context, st store.Store, dbPath, repoDir, semanticDiff string) error {
	filePaths := changedFilesFromSemanticDiff(semanticDiff)
	if len(filePaths) == 0 {
		dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)", filepath.ToSlash(dbPath))
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return err
		}
		defer db.Close()

		rows, err := db.QueryContext(ctx, `SELECT DISTINCT file_path FROM symbols`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var fp string
			if err := rows.Scan(&fp); err != nil {
				_ = rows.Close()
				return err
			}
			filePaths = append(filePaths, fp)
		}
		_ = rows.Close()
	}

	for _, rel := range filePaths {
		syms, err := st.ListSymbolsByFile(ctx, rel)
		if err != nil || len(syms) == 0 {
			continue
		}
		sort.Slice(syms, func(i, j int) bool {
			if syms[i].StartLine != syms[j].StartLine {
				return syms[i].StartLine < syms[j].StartLine
			}
			return syms[i].EndLine < syms[j].EndLine
		})

		target := filepath.Join(repoDir, filepath.FromSlash(rel))
		existing, err := os.ReadFile(target)
		var rendered string
		if err == nil {
			rendered = spliceFileSymbols(string(existing), syms)
		} else {
			rendered = renderNewFileSymbols(syms)
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(rendered), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func spliceFileSymbols(existing string, syms []store.Symbol) string {
	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	lineCount := len(lines)
	if strings.HasSuffix(normalized, "\n") && lineCount > 0 {
		lineCount--
	}

	var inRange []store.Symbol
	var appended []store.Symbol
	for _, sym := range syms {
		if sym.StartLine >= 1 && sym.EndLine >= sym.StartLine && sym.EndLine <= lineCount {
			inRange = append(inRange, sym)
		} else {
			appended = append(appended, sym)
		}
	}

	var outLines []string
	cursor := 0
	for _, sym := range inRange {
		startIdx := sym.StartLine - 1
		if startIdx < cursor {
			continue
		}
		outLines = append(outLines, lines[cursor:startIdx]...)
		body := strings.TrimRight(strings.ReplaceAll(sym.Body, "\r\n", "\n"), "\n")
		outLines = append(outLines, strings.Split(body, "\n")...)
		cursor = sym.EndLine
	}
	outLines = append(outLines, lines[cursor:]...)

	if len(appended) > 0 {
		for len(outLines) > 0 && outLines[len(outLines)-1] == "" {
			outLines = outLines[:len(outLines)-1]
		}
		for _, sym := range appended {
			if len(outLines) > 0 {
				outLines = append(outLines, "")
			}
			body := strings.TrimSpace(strings.ReplaceAll(sym.Body, "\r\n", "\n"))
			outLines = append(outLines, strings.Split(body, "\n")...)
		}
		outLines = append(outLines, "")
	}

	return strings.Join(outLines, "\n")
}

func renderNewFileSymbols(syms []store.Symbol) string {
	var out strings.Builder
	if len(syms) > 0 && syms[0].Language == "go" {
		out.WriteString("package main\n\n")
	}
	for i, sym := range syms {
		if i > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString(strings.TrimSpace(sym.Body))
	}
	out.WriteString("\n")
	return out.String()
}

func formatGitCommitMessage(cs store.ChangeSet) string {
	firstLine := strings.SplitN(strings.TrimSpace(cs.Intent), "\n", 2)[0]
	return fmt.Sprintf(
		"svcs: %s\n\nIntent: %s\nSemantic-Diff: %s\nVerification-Proof: %s\nSVCS-ChangeSet: %s",
		firstLine,
		cs.Intent,
		cs.SemanticDiff,
		cs.VerificationProof,
		cs.ID,
	)
}

func pruneDeletedFile(ctx context.Context, st store.Store, filePath string) (bool, error) {
	syms, err := st.ListSymbolsByFile(ctx, filePath)
	if err != nil {
		return false, err
	}
	if len(syms) == 0 {
		return false, nil
	}
	for _, sym := range syms {
		if err := st.DeleteEdgesFrom(ctx, sym.ID); err != nil {
			return false, err
		}
		if err := st.DeleteSymbol(ctx, sym.ID); err != nil {
			return false, err
		}
	}
	return true, nil
}

func changedFilesFromSemanticDiff(semanticDiff string) []string {
	var raw []string
	var canonical struct {
		Changes []struct {
			FilePath string `json:"file_path"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(semanticDiff), &canonical); err == nil && len(canonical.Changes) > 0 {
		for _, c := range canonical.Changes {
			if c.FilePath != "" {
				raw = append(raw, c.FilePath)
			}
		}
	} else {
		var legacy []struct {
			FilePath string `json:"file_path"`
		}
		if err := json.Unmarshal([]byte(semanticDiff), &legacy); err == nil {
			for _, entry := range legacy {
				if entry.FilePath != "" {
					raw = append(raw, entry.FilePath)
				}
			}
		}
	}
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, fp := range raw {
		if !seen[fp] {
			seen[fp] = true
			out = append(out, fp)
		}
	}
	return out
}

func removeDeletedDiffFiles(ctx context.Context, st store.Store, semanticDiff, repoDir string) error {
	var paths []string
	var canonical struct {
		Changes []struct {
			ChangeType string `json:"change_type"`
			FilePath   string `json:"file_path"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(semanticDiff), &canonical); err == nil && len(canonical.Changes) > 0 {
		for _, c := range canonical.Changes {
			if c.ChangeType == "deleted" && c.FilePath != "" {
				paths = append(paths, c.FilePath)
			}
		}
	} else {
		var legacy []struct {
			Action   string `json:"action"`
			FilePath string `json:"file_path"`
		}
		if err := json.Unmarshal([]byte(semanticDiff), &legacy); err != nil {
			return nil
		}
		for _, entry := range legacy {
			if entry.Action == "deleted" && entry.FilePath != "" {
				paths = append(paths, entry.FilePath)
			}
		}
	}

	seen := make(map[string]bool, len(paths))
	for _, fp := range paths {
		if seen[fp] {
			continue
		}
		seen[fp] = true
		syms, err := st.ListSymbolsByFile(ctx, fp)
		if err != nil || len(syms) > 0 {
			continue
		}
		target := filepath.Join(repoDir, filepath.FromSlash(fp))
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
