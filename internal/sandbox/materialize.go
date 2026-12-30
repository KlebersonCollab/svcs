package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kleber/svcs/internal/ignore"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

// Workspace represents an ephemeral materialized directory for an Intent Namespace.
type Workspace struct {
	RootDir       string
	RenderedFiles []string
	LinkedFiles   []string
}

// Cleanup removes the ephemeral workspace directory and all its contents.
func (w *Workspace) Cleanup() error {
	if w == nil || w.RootDir == "" {
		return nil
	}
	return os.RemoveAll(w.RootDir)
}

// MaterializeOptions configures ephemeral workspace creation.
type MaterializeOptions struct {
	SourceDir         string
	TempBaseDir       string
	ForceCopyFallback bool
}

// MaterializeWorkspace creates a temporary workspace from sourceDir and applies overlay symbols from intentID.
func MaterializeWorkspace(ctx context.Context, mgr *namespace.Manager, intentID string, opts MaterializeOptions) (*Workspace, error) {
	if mgr == nil {
		return nil, errors.New("namespace manager is required")
	}
	if opts.SourceDir == "" {
		return nil, errors.New("source directory is required")
	}
	if _, err := mgr.Get(ctx, intentID); err != nil {
		return nil, err
	}

	overlaySyms, err := mgr.ListOverlaySymbols(ctx, intentID)
	if err != nil {
		return nil, err
	}
	deletedIDs, err := mgr.ListDeletedSymbolIDs(ctx, intentID)
	if err != nil {
		return nil, err
	}

	byFile := make(map[string][]store.Symbol)
	for _, sym := range overlaySyms {
		rel := filepath.ToSlash(filepath.Clean(sym.FilePath))
		byFile[rel] = append(byFile[rel], sym)
	}

	deletedByFile := make(map[string][]store.Symbol)
	deletedIDSet := make(map[string]bool, len(deletedIDs))
	for _, id := range deletedIDs {
		deletedIDSet[id] = true
		before, err := mgr.BaseStore().GetSymbol(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("lookup deleted symbol %s: %w", id, err)
		}
		rel := filepath.ToSlash(filepath.Clean(before.FilePath))
		deletedByFile[rel] = append(deletedByFile[rel], before)
	}

	rootDir, err := os.MkdirTemp(opts.TempBaseDir, "svcs-ws-*")
	if err != nil {
		return nil, fmt.Errorf("create temp workspace: %w", err)
	}

	ws := &Workspace{RootDir: rootDir}
	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_ = ws.Cleanup()
		}
	}()

	matcher, err := ignore.LoadFromDir(opts.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("load ignore rules: %w", err)
	}

	renderedSet := make(map[string]bool)
	err = filepath.WalkDir(opts.SourceDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		relOS, err := filepath.Rel(opts.SourceDir, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(relOS)
		if relSlash == "." {
			return nil
		}
		if d.IsDir() {
			if matcher.ShouldSkipDir(relSlash) {
				return filepath.SkipDir
			}
			return nil
		}
		if matcher.Match(relSlash, false) {
			return nil
		}

		dstPath := filepath.Join(rootDir, relOS)

		syms, modified := byFile[relSlash]
		delSyms, hasDeletions := deletedByFile[relSlash]
		if modified || hasDeletions {
			if hasDeletions && !modified {
				baseSyms, err := mgr.BaseStore().ListSymbolsByFile(ctx, relSlash)
				if err == nil && len(baseSyms) > 0 {
					remaining := 0
					for _, bs := range baseSyms {
						if !deletedIDSet[bs.ID] {
							remaining++
						}
					}
					if remaining == 0 {
						ws.RenderedFiles = append(ws.RenderedFiles, relSlash)
						renderedSet[relSlash] = true
						return nil
					}
				}
			}
			if err := renderPatchedFile(ctx, mgr.BaseStore(), path, dstPath, relSlash, syms, delSyms); err != nil {
				return err
			}
			ws.RenderedFiles = append(ws.RenderedFiles, relSlash)
			renderedSet[relSlash] = true
			return nil
		}

		if err := LinkOrCopyFile(path, dstPath, opts.ForceCopyFallback); err != nil {
			return err
		}
		ws.LinkedFiles = append(ws.LinkedFiles, relSlash)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("materialize source tree: %w", err)
	}

	// Render any brand-new files that exist only in the namespace overlay.
	for relSlash, syms := range byFile {
		if renderedSet[relSlash] {
			continue
		}
		dstPath := filepath.Join(rootDir, filepath.FromSlash(relSlash))
		if err := renderNewFile(dstPath, relSlash, syms); err != nil {
			return nil, err
		}
		ws.RenderedFiles = append(ws.RenderedFiles, relSlash)
	}

	sort.Strings(ws.RenderedFiles)
	sort.Strings(ws.LinkedFiles)
	cleanupOnErr = false
	return ws, nil
}

// LinkOrCopyFile hardlinks src to dst when supported, falling back to file copy.
func LinkOrCopyFile(src, dst string, forceCopyFallback bool) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create parent dir for %s: %w", dst, err)
	}
	if !forceCopyFallback {
		if err := os.Link(src, dst); err == nil {
			return nil
		}
	}
	return copyFile(src, dst)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", src, err)
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("copy %s to %s: %w", src, dst, err)
	}
	return out.Close()
}

func renderPatchedFile(ctx context.Context, base store.Store, srcPath, dstPath, relSlash string, overlaySyms, deletedSyms []store.Symbol) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", srcPath, err)
	}

	type replacement struct {
		startLine int
		endLine   int
		body      string
		isDelete  bool
	}

	var replacements []replacement
	var additions []store.Symbol

	for _, del := range deletedSyms {
		replacements = append(replacements, replacement{
			startLine: del.StartLine,
			endLine:   del.EndLine,
			isDelete:  true,
		})
	}

	for _, sym := range overlaySyms {
		before, err := base.GetSymbol(ctx, sym.ID)
		if errors.Is(err, store.ErrNotFound) {
			additions = append(additions, sym)
			continue
		}
		if err != nil {
			return fmt.Errorf("lookup base symbol %s: %w", sym.ID, err)
		}
		replacements = append(replacements, replacement{
			startLine: before.StartLine,
			endLine:   before.EndLine,
			body:      sym.Body,
		})
	}

	// Apply replacements from bottom to top so earlier line numbers stay valid.
	sort.Slice(replacements, func(i, j int) bool {
		return replacements[i].startLine > replacements[j].startLine
	})

	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for _, rep := range replacements {
		startIdx := rep.startLine - 1
		endIdx := rep.endLine
		if startIdx < 0 {
			startIdx = 0
		}
		if endIdx > len(lines) {
			endIdx = len(lines)
		}
		if startIdx > endIdx {
			continue
		}
		if rep.isDelete {
			updated := make([]string, 0, len(lines)-(endIdx-startIdx))
			updated = append(updated, lines[:startIdx]...)
			updated = append(updated, lines[endIdx:]...)
			lines = updated
			continue
		}
		bodyLines := strings.Split(strings.ReplaceAll(rep.body, "\r\n", "\n"), "\n")
		updated := make([]string, 0, len(lines)-(endIdx-startIdx)+len(bodyLines))
		updated = append(updated, lines[:startIdx]...)
		updated = append(updated, bodyLines...)
		updated = append(updated, lines[endIdx:]...)
		lines = updated
	}

	content := strings.Join(lines, "\n")
	for _, add := range additions {
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += "\n" + add.Body + "\n"
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return fmt.Errorf("create parent dir for %s: %w", dstPath, err)
	}
	if err := os.WriteFile(dstPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write rendered %s: %w", relSlash, err)
	}
	return nil
}

func renderNewFile(dstPath, relSlash string, syms []store.Symbol) error {
	sort.Slice(syms, func(i, j int) bool {
		return syms[i].StartLine < syms[j].StartLine
	})

	var b strings.Builder
	if strings.EqualFold(filepath.Ext(relSlash), ".go") {
		if len(syms) == 0 || !strings.HasPrefix(strings.TrimSpace(syms[0].Body), "package ") {
			pkgName := detectGoPackageName(filepath.Dir(dstPath))
			b.WriteString("package " + pkgName + "\n\n")
		}
	}
	for i, s := range syms {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(s.Body)
		b.WriteString("\n")
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return fmt.Errorf("create parent dir for %s: %w", dstPath, err)
	}
	return os.WriteFile(dstPath, []byte(b.String()), 0o644)
}

func detectGoPackageName(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "main"
	}

	var fallbackPkg string
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		pkg := parsePackageClause(string(raw))
		if pkg == "" {
			continue
		}
		if !strings.HasSuffix(entry.Name(), "_test.go") && !strings.HasSuffix(pkg, "_test") {
			return pkg
		}
		if fallbackPkg == "" {
			fallbackPkg = strings.TrimSuffix(pkg, "_test")
		}
	}
	if fallbackPkg != "" {
		return fallbackPkg
	}
	return "main"
}

func parsePackageClause(src string) string {
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 && fields[0] == "package" {
			return strings.TrimSuffix(fields[1], ";")
		}
	}
	return ""
}
