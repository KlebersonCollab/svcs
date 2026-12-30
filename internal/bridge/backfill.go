package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/ignore"
	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

// BackfillOptions configures historical Git commit ingestion into SVCS ChangeSets.
type BackfillOptions struct {
	Limit int
}

// BackfillResult summarizes historical Git commit ingestion.
type BackfillResult struct {
	CommitsProcessed  int
	ChangeSetsCreated int
}

// BackfillGitHistory walks Git commit history in chronological order and records
// each non-SVCS commit with supported symbol deltas as a historical ChangeSet.
func BackfillGitHistory(ctx context.Context, repoDir string, opts BackfillOptions) (BackfillResult, error) {
	if !isGitRepo(repoDir) {
		return BackfillResult{}, ErrNotAGitRepo
	}

	dbPath := filepath.Join(repoDir, ".svcs", "svcs.db")
	st, err := store.OpenSQLite(ctx, dbPath)
	if err != nil {
		return BackfillResult{}, err
	}
	defer st.Close()

	return backfillGitHistoryWithStore(ctx, st, repoDir, opts)
}

func backfillGitHistoryWithStore(ctx context.Context, st store.Store, repoDir string, opts BackfillOptions) (BackfillResult, error) {
	if _, err := gitOutput(repoDir, "rev-parse", "--verify", "HEAD"); err != nil {
		return BackfillResult{}, nil
	}

	args := []string{"rev-list"}
	if opts.Limit > 0 {
		args = append(args, "-n", strconv.Itoa(opts.Limit))
	}
	args = append(args, "--reverse", "HEAD")

	out, err := gitOutput(repoDir, args...)
	if err != nil {
		return BackfillResult{}, err
	}
	if out == "" {
		return BackfillResult{}, nil
	}

	var res BackfillResult
	for _, line := range strings.Split(out, "\n") {
		sha := strings.TrimSpace(line)
		if sha == "" {
			continue
		}
		res.CommitsProcessed++
		created, err := ingestGitCommitChangeSet(ctx, st, repoDir, sha)
		if err != nil {
			return res, fmt.Errorf("backfill commit %s: %w", sha, err)
		}
		if created {
			res.ChangeSetsCreated++
		}
	}
	return res, nil
}

func ingestGitCommitChangeSet(ctx context.Context, st store.Store, repoDir, sha string) (bool, error) {
	id := "git-" + sha
	if _, err := st.GetChangeSet(ctx, id); err == nil {
		return false, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return false, err
	}

	metaRaw, err := gitRawOutput(repoDir, "show", "-s", "--format=%P%x1f%aI%x1f%s%x1f%B", sha)
	if err != nil {
		return false, err
	}
	parts := strings.SplitN(string(metaRaw), "\x1f", 4)
	if len(parts) < 4 {
		return false, fmt.Errorf("unexpected git show metadata format for %s", sha)
	}

	parents := strings.Fields(strings.TrimSpace(parts[0]))
	var parentSHA string
	if len(parents) > 0 {
		parentSHA = parents[0]
	}
	authorDate := strings.TrimSpace(parts[1])
	subject := strings.TrimSpace(parts[2])
	body := parts[3]

	if strings.Contains(body, "SVCS-ChangeSet:") {
		return false, nil
	}

	matcher, err := ignore.LoadFromDir(repoDir)
	if err != nil {
		return false, fmt.Errorf("load ignore rules: %w", err)
	}

	diffOut, err := gitOutput(repoDir, "-c", "core.quotePath=false", "diff-tree", "--no-commit-id", "--name-status", "-r", "--root", "--first-parent", sha)
	if err != nil {
		return false, err
	}
	if diffOut == "" {
		return false, nil
	}

	diff := graph.SemanticDiff{
		IntentID: id,
	}

	for _, line := range strings.Split(diffOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		status := fields[0]

		switch {
		case strings.HasPrefix(status, "R") && len(fields) >= 3:
			oldPath := filepath.ToSlash(fields[1])
			newPath := filepath.ToSlash(fields[2])
			if !matcher.Match(oldPath, false) && parentSHA != "" {
				changes, err := diffFileSymbolsAtCommits(ctx, repoDir, parentSHA, "", oldPath, true, false)
				if err != nil {
					return false, err
				}
				diff.Changes = append(diff.Changes, changes...)
			}
			if !matcher.Match(newPath, false) {
				changes, err := diffFileSymbolsAtCommits(ctx, repoDir, "", sha, newPath, false, true)
				if err != nil {
					return false, err
				}
				diff.Changes = append(diff.Changes, changes...)
			}
		case strings.HasPrefix(status, "C") && len(fields) >= 3:
			newPath := filepath.ToSlash(fields[2])
			if !matcher.Match(newPath, false) {
				changes, err := diffFileSymbolsAtCommits(ctx, repoDir, "", sha, newPath, false, true)
				if err != nil {
					return false, err
				}
				diff.Changes = append(diff.Changes, changes...)
			}
		default:
			filePath := filepath.ToSlash(fields[1])
			if matcher.Match(filePath, false) {
				continue
			}
			hasOld := parentSHA != "" && status != "A"
			hasNew := status != "D"
			changes, err := diffFileSymbolsAtCommits(ctx, repoDir, parentSHA, sha, filePath, hasOld, hasNew)
			if err != nil {
				return false, err
			}
			diff.Changes = append(diff.Changes, changes...)
		}
	}

	if len(diff.Changes) == 0 {
		return false, nil
	}

	diffBytes, err := json.Marshal(diff)
	if err != nil {
		return false, fmt.Errorf("marshal semantic diff: %w", err)
	}

	var parentID string
	if parentSHA != "" {
		candidateParent := "git-" + parentSHA
		if _, err := st.GetChangeSet(ctx, candidateParent); err == nil {
			parentID = candidateParent
		}
	}

	shortSHA := sha
	if len(shortSHA) > 7 {
		shortSHA = shortSHA[:7]
	}

	cs := store.ChangeSet{
		ID:                id,
		ParentID:          parentID,
		Intent:            fmt.Sprintf("[git %s] %s", shortSHA, subject),
		SemanticDiff:      string(diffBytes),
		VerificationProof: fmt.Sprintf(`{"source":"git-backfill","commit_sha":"%s"}`, sha),
		CreatedAt:         authorDate,
	}
	if err := st.SaveChangeSet(ctx, cs); err != nil {
		return false, err
	}
	return true, nil
}

func diffFileSymbolsAtCommits(ctx context.Context, repoDir, oldSHA, newSHA, filePath string, hasOld, hasNew bool) ([]graph.SymbolDiff, error) {
	var oldSyms []store.Symbol
	if hasOld && oldSHA != "" {
		oldSrc, err := gitRawOutput(repoDir, "show", fmt.Sprintf("%s:%s", oldSHA, filePath))
		if err != nil {
			return nil, err
		}
		parsed, err := parser.ParseFile(ctx, filePath, oldSrc)
		if err != nil {
			// Historical commits may contain broken syntax or unsupported files; skip gracefully.
			return nil, nil
		}
		oldSyms = parsed.Symbols
	}

	var newSyms []store.Symbol
	if hasNew && newSHA != "" {
		newSrc, err := gitRawOutput(repoDir, "show", fmt.Sprintf("%s:%s", newSHA, filePath))
		if err != nil {
			return nil, err
		}
		parsed, err := parser.ParseFile(ctx, filePath, newSrc)
		if err != nil {
			// Historical commits may contain broken syntax or unsupported files; skip gracefully.
			return nil, nil
		}
		newSyms = parsed.Symbols
	}

	return diffParsedSymbols(filePath, oldSyms, newSyms), nil
}

func diffParsedSymbols(filePath string, oldSyms, newSyms []store.Symbol) []graph.SymbolDiff {
	oldMatched := make([]bool, len(oldSyms))
	newMatched := make([]bool, len(newSyms))

	oldIDs := make([]string, len(oldSyms))
	for i, s := range oldSyms {
		oldIDs[i] = store.GenerateSymbolID(s)
	}
	newIDs := make([]string, len(newSyms))
	for i, s := range newSyms {
		newIDs[i] = store.GenerateSymbolID(s)
	}

	var changes []graph.SymbolDiff

	// Pass 1: exact SymbolID match (same kind, name, signature).
	oldByID := make(map[string][]int, len(oldSyms))
	for i, id := range oldIDs {
		oldByID[id] = append(oldByID[id], i)
	}
	for j, newSym := range newSyms {
		candidates := oldByID[newIDs[j]]
		for _, i := range candidates {
			if oldMatched[i] {
				continue
			}
			oldMatched[i] = true
			newMatched[j] = true
			if d, changed := buildModifiedSymbolDiff(filePath, oldSyms[i], newSym, newIDs[j]); changed {
				changes = append(changes, d)
			}
			break
		}
	}

	// Pass 2: (Kind, Name) match for signature changes.
	oldByKindName := make(map[string][]int, len(oldSyms))
	for i, s := range oldSyms {
		if oldMatched[i] {
			continue
		}
		key := s.Kind + "\x00" + s.Name
		oldByKindName[key] = append(oldByKindName[key], i)
	}
	for j, newSym := range newSyms {
		if newMatched[j] {
			continue
		}
		key := newSym.Kind + "\x00" + newSym.Name
		for _, i := range oldByKindName[key] {
			if oldMatched[i] {
				continue
			}
			oldMatched[i] = true
			newMatched[j] = true
			if d, changed := buildModifiedSymbolDiff(filePath, oldSyms[i], newSym, newIDs[j]); changed {
				changes = append(changes, d)
			}
			break
		}
	}

	// Remaining new symbols are added.
	for j, newSym := range newSyms {
		if newMatched[j] {
			continue
		}
		changes = append(changes, graph.SymbolDiff{
			SymbolID:         newIDs[j],
			Name:             newSym.Name,
			Kind:             newSym.Kind,
			FilePath:         filePath,
			ChangeType:       "added",
			AfterSignature:   newSym.Signature,
			AfterContentHash: newSym.ContentHash,
			Summary:          fmt.Sprintf("added %s %s in %s", newSym.Kind, newSym.Name, filePath),
		})
	}

	// Remaining old symbols are deleted.
	for i, oldSym := range oldSyms {
		if oldMatched[i] {
			continue
		}
		changes = append(changes, graph.SymbolDiff{
			SymbolID:          oldIDs[i],
			Name:              oldSym.Name,
			Kind:              oldSym.Kind,
			FilePath:          filePath,
			ChangeType:        "deleted",
			BeforeSignature:   oldSym.Signature,
			AfterSignature:    "",
			SignatureChanged:  true,
			BeforeContentHash: oldSym.ContentHash,
			AfterContentHash:  "",
			Summary:           fmt.Sprintf("deleted %s %s in %s", oldSym.Kind, oldSym.Name, filePath),
		})
	}

	return changes
}

func buildModifiedSymbolDiff(filePath string, oldSym, newSym store.Symbol, newID string) (graph.SymbolDiff, bool) {
	if oldSym.ContentHash == newSym.ContentHash && oldSym.Signature == newSym.Signature && oldSym.Body == newSym.Body {
		return graph.SymbolDiff{}, false
	}
	sigChanged := oldSym.Signature != newSym.Signature
	summary := fmt.Sprintf("modified %s %s (signature unchanged)", newSym.Kind, newSym.Name)
	if sigChanged {
		summary = fmt.Sprintf("modified %s %s (signature changed: %s -> %s)", newSym.Kind, newSym.Name, oldSym.Signature, newSym.Signature)
	}
	return graph.SymbolDiff{
		SymbolID:          newID,
		Name:              newSym.Name,
		Kind:              newSym.Kind,
		FilePath:          filePath,
		ChangeType:        "modified",
		BeforeSignature:   oldSym.Signature,
		AfterSignature:    newSym.Signature,
		SignatureChanged:  sigChanged,
		BeforeContentHash: oldSym.ContentHash,
		AfterContentHash:  newSym.ContentHash,
		Summary:           summary,
	}, true
}

func gitRawOutput(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("git %v: %w (%s)", args, err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("git %v: %w", args, err)
	}
	return out, nil
}
