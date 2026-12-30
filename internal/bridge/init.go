package bridge

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/ignore"
	"github.com/kleber/svcs/internal/parser"
	"github.com/kleber/svcs/internal/store"
)

var (
	ErrNotAGitRepo    = errors.New("not a git repository")
	ErrDirtyWorktree  = errors.New("git working tree has uncommitted changes")
	ErrUnverifiedSync = errors.New("cannot sync unverified changeset")
)

const bridgeStateFile = "bridge_state.json"

// InitOptions configures svcs init behavior.
type InitOptions struct {
	RequireGit      bool
	NoHooks         bool
	BackfillHistory bool
	BackfillLimit   int
}

// InitResult summarizes the outcome of svcs init.
type InitResult struct {
	HeadSHA              string
	IndexedFiles         int
	IndexedSymbols       int
	BackfilledChangeSets int
}

type bridgeState struct {
	LastSyncedSHA     string `json:"last_synced_sha"`
	LastChangeSetID   string `json:"last_changeset_id,omitempty"`
}

// Init ingests an existing Git repository into .svcs/svcs.db and protects .svcs/ from Git tracking.
func Init(ctx context.Context, repoDir string, opts InitOptions) (InitResult, error) {
	isGit := isGitRepo(repoDir)
	if opts.RequireGit && !isGit {
		return InitResult{}, ErrNotAGitRepo
	}

	var headSHA string
	var files []string
	var err error

	if isGit {
		headSHA, err = gitOutput(repoDir, "rev-parse", "HEAD")
		if err != nil {
			headSHA = ""
		}
		files, err = gitTrackedFiles(repoDir)
		if err != nil {
			return InitResult{}, err
		}
		if err := ensureGitExclude(repoDir, !opts.NoHooks); err != nil {
			return InitResult{}, err
		}
	} else {
		files, err = walkRepoFiles(repoDir)
		if err != nil {
			return InitResult{}, err
		}
	}

	dbPath := filepath.Join(repoDir, ".svcs", "svcs.db")
	st, err := store.OpenSQLite(ctx, dbPath)
	if err != nil {
		return InitResult{}, err
	}
	defer st.Close()

	res := InitResult{HeadSHA: headSHA}
	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(rel)))
		if err != nil {
			return InitResult{}, fmt.Errorf("read %s: %w", rel, err)
		}
		syms, err := graph.IndexFile(ctx, st, rel, src)
		if err != nil {
			if errors.Is(err, parser.ErrUnsupportedLanguage) {
				continue
			}
			return InitResult{}, fmt.Errorf("index %s: %w", rel, err)
		}
		res.IndexedFiles++
		res.IndexedSymbols += len(syms)
	}

	if err := pruneStaleFilesOnInit(ctx, st, dbPath, files); err != nil {
		return InitResult{}, err
	}
	if isGit && opts.BackfillHistory {
		bfRes, err := backfillGitHistoryWithStore(ctx, st, repoDir, BackfillOptions{Limit: opts.BackfillLimit})
		if err != nil {
			return InitResult{}, err
		}
		res.BackfilledChangeSets = bfRes.ChangeSetsCreated
	}
	state, err := loadBridgeState(repoDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return InitResult{}, err
	}
	state.LastSyncedSHA = headSHA
	if err := saveBridgeState(repoDir, state); err != nil {
		return InitResult{}, err
	}
	if !opts.NoHooks {
		if err := installDefaultHooks(repoDir); err != nil {
			return InitResult{}, err
		}
	}
	return res, nil
}

func isGitRepo(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && info.IsDir()
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %w (%s)", args, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func gitTrackedFiles(dir string) ([]string, error) {
	matcher, err := ignore.LoadFromDir(dir)
	if err != nil {
		return nil, fmt.Errorf("load ignore rules: %w", err)
	}
	out, err := gitOutput(dir, "ls-files")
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

func walkRepoFiles(dir string) ([]string, error) {
	matcher, err := ignore.LoadFromDir(dir)
	if err != nil {
		return nil, fmt.Errorf("load ignore rules: %w", err)
	}
	var files []string
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		if slashRel == "." {
			return nil
		}
		if d.IsDir() {
			if matcher.ShouldSkipDir(slashRel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !matcher.Match(slashRel, false) {
			files = append(files, slashRel)
		}
		return nil
	})
	return files, err
}

func ensureGitExclude(repoDir string, excludeHooks bool) error {
	excludePath := filepath.Join(repoDir, ".git", "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(excludePath), 0o755); err != nil {
		return fmt.Errorf("mkdir .git/info: %w", err)
	}
	existing, err := os.ReadFile(excludePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .git/info/exclude: %w", err)
	}
	patterns := []string{".svcs/"}
	if excludeHooks {
		patterns = append(patterns, ".agents/hooks.json", ".agents/scripts/svcs-hook.js")
	}
	content := string(existing)
	existingLines := make(map[string]struct{})
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			existingLines[trimmed] = struct{}{}
		}
	}
	added := false
	for _, p := range patterns {
		if _, ok := existingLines[p]; !ok {
			if content != "" && !strings.HasSuffix(content, "\n") {
				content += "\n"
			}
			content += p + "\n"
			existingLines[p] = struct{}{}
			added = true
		}
	}
	if !added {
		return nil
	}
	return os.WriteFile(excludePath, []byte(content), 0o644)
}

func loadBridgeState(repoDir string) (bridgeState, error) {
	data, err := os.ReadFile(filepath.Join(repoDir, ".svcs", bridgeStateFile))
	if err != nil {
		return bridgeState{}, err
	}
	var st bridgeState
	if err := json.Unmarshal(data, &st); err != nil {
		return bridgeState{}, err
	}
	return st, nil
}

func saveBridgeState(repoDir string, state bridgeState) error {
	path := filepath.Join(repoDir, ".svcs", bridgeStateFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func pruneStaleFilesOnInit(ctx context.Context, st store.Store, dbPath string, currentFiles []string) error {
	active := make(map[string]struct{}, len(currentFiles))
	for _, f := range currentFiles {
		active[filepath.ToSlash(f)] = struct{}{}
	}

	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(2000)", filepath.ToSlash(dbPath)))
	if err != nil {
		return fmt.Errorf("open db for init prune: %w", err)
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, "SELECT DISTINCT file_path FROM symbols")
	if err != nil {
		return fmt.Errorf("query tracked file_path: %w", err)
	}
	var stale []string
	for rows.Next() {
		var fp string
		if err := rows.Scan(&fp); err == nil {
			if _, ok := active[filepath.ToSlash(fp)]; !ok {
				stale = append(stale, fp)
			}
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	_ = db.Close()

	for _, fp := range stale {
		if _, err := pruneDeletedFile(ctx, st, fp); err != nil {
			return fmt.Errorf("prune stale %s: %w", fp, err)
		}
	}
	return nil
}
