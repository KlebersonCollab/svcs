package ignore

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

type rule struct {
	pattern string
	negate  bool
	dirOnly bool
	hasSlash bool
}

// Matcher evaluates .gitignore and .svcsignore rules against repository-relative paths.
type Matcher struct {
	rules []rule
}

// LoadFromDir loads .gitignore and .svcsignore from dir if present.
// Missing ignore files are not an error; .git and .svcs are always ignored.
func LoadFromDir(dir string) (*Matcher, error) {
	m := &Matcher{}
	for _, name := range []string{".gitignore", ".svcsignore"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		m.AddPatterns(string(data))
	}
	return m, nil
}

// AddPatterns parses newline-separated gitignore-style patterns and appends them to the matcher.
func (m *Matcher) AddPatterns(content string) {
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		var r rule
		if strings.HasPrefix(trimmed, "!") {
			r.negate = true
			trimmed = trimmed[1:]
		}
		if strings.HasSuffix(trimmed, "/") {
			r.dirOnly = true
			trimmed = strings.TrimSuffix(trimmed, "/")
		}
		anchored := strings.HasPrefix(trimmed, "/")
		trimmed = strings.TrimPrefix(trimmed, "/")
		if trimmed == "" {
			continue
		}
		r.pattern = filepath.ToSlash(trimmed)
		r.hasSlash = anchored || strings.Contains(r.pattern, "/")
		m.rules = append(m.rules, r)
	}
}

// Match returns true if relPath should be ignored.
func (m *Matcher) Match(relPath string, isDir bool) bool {
	norm := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(relPath)), "./")
	if norm == "" || norm == "." {
		return false
	}

	// BR-1: .git and .svcs are unconditionally ignored.
	if norm == ".git" || strings.HasPrefix(norm, ".git/") || norm == ".svcs" || strings.HasPrefix(norm, ".svcs/") {
		return true
	}

	ignored := false
	for _, r := range m.rules {
		if matchRule(r, norm, isDir) {
			ignored = !r.negate
		}
	}
	return ignored
}

// ShouldSkipDir returns true when a directory can be safely skipped during tree traversal
// (i.e., it is ignored and no negation rule could re-include a file inside it).
func (m *Matcher) ShouldSkipDir(relPath string) bool {
	if !m.Match(relPath, true) {
		return false
	}
	norm := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(relPath)), "./")
	if norm == ".git" || strings.HasPrefix(norm, ".git/") || norm == ".svcs" || strings.HasPrefix(norm, ".svcs/") {
		return true
	}
	for _, r := range m.rules {
		if !r.negate {
			continue
		}
		if !r.hasSlash || strings.HasPrefix(r.pattern, norm+"/") || strings.HasPrefix(r.pattern, "**/") {
			return false
		}
	}
	return true
}

func matchRule(r rule, norm string, isDir bool) bool {
	if r.dirOnly {
		if isDir && matchPattern(r, norm) {
			return true
		}
		// Any file nested under an ignored directory is also ignored unless negated explicitly.
		parts := strings.Split(norm, "/")
		for i := 1; i < len(parts); i++ {
			prefix := strings.Join(parts[:i], "/")
			if matchPattern(r, prefix) {
				return true
			}
		}
		return false
	}
	return matchPattern(r, norm)
}

func matchPattern(r rule, norm string) bool {
	if !r.hasSlash {
		base := path.Base(norm)
		if ok, _ := path.Match(r.pattern, base); ok {
			return true
		}
	}
	if ok, _ := path.Match(r.pattern, norm); ok {
		return true
	}
	if strings.Contains(r.pattern, "**") {
		pat := strings.ReplaceAll(r.pattern, "**/", "")
		if ok, _ := path.Match(pat, path.Base(norm)); ok {
			return true
		}
		if ok, _ := path.Match(pat, norm); ok {
			return true
		}
	}
	return false
}
