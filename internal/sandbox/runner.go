package sandbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/store"
)

var (
	ErrInvalidTimeout     = errors.New("invalid timeout_seconds")
	ErrVerificationFailed = errors.New("verification failed")
)

// VerificationProof records the deterministic result of a scoped sandbox test run.
type VerificationProof struct {
	IntentID     string   `json:"intent_id"`
	TestsRun     []string `json:"tests_run"`
	Command      string   `json:"command"`
	ExitCode     int      `json:"exit_code"`
	OutputSHA256 string   `json:"output_sha256"`
	Output       string   `json:"output,omitempty"`
	DurationMs   int64    `json:"duration_ms"`
}

// JSON serializes the VerificationProof for storage in ChangeSet.VerificationProof.
func (p VerificationProof) JSON() string {
	b, err := json.Marshal(p)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// VerifyOptions configures scoped test execution inside an Ephemeral Workspace.
type VerifyOptions struct {
	SourceDir         string
	TempBaseDir       string
	TimeoutSeconds    int
	ForceCopyFallback bool
	Env               []string
}

// FindAffectedTests traverses incoming verifies and calls edges from modified overlay symbols.
func FindAffectedTests(ctx context.Context, mgr *namespace.Manager, intentID string) ([]store.Symbol, error) {
	if mgr == nil {
		return nil, errors.New("namespace manager is required")
	}
	overlaySyms, err := mgr.ListOverlaySymbols(ctx, intentID)
	if err != nil {
		return nil, err
	}

	type queueItem struct {
		id  string
		hop int
	}

	visited := make(map[string]bool)
	testMap := make(map[string]store.Symbol)
	var queue []queueItem

	for _, sym := range overlaySyms {
		visited[sym.ID] = true
		queue = append(queue, queueItem{id: sym.ID, hop: 0})
		if isTestSymbol(sym) {
			testMap[sym.ID] = sym
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.hop >= graph.MaxQueryDepth {
			continue
		}

		inEdges, err := mgr.EffectiveEdgesTo(ctx, intentID, cur.id)
		if err != nil {
			return nil, err
		}
		for _, e := range inEdges {
			if e.Kind != store.EdgeVerifies && e.Kind != store.EdgeCalls {
				continue
			}
			caller, err := mgr.GetSymbol(ctx, intentID, e.FromID)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					continue
				}
				return nil, err
			}
			if e.Kind == store.EdgeVerifies || isTestSymbol(caller) {
				testMap[caller.ID] = caller
			}
			if !visited[caller.ID] {
				visited[caller.ID] = true
				queue = append(queue, queueItem{id: caller.ID, hop: cur.hop + 1})
			}
		}
	}

	tests := make([]store.Symbol, 0, len(testMap))
	for _, t := range testMap {
		tests = append(tests, t)
	}
	sort.Slice(tests, func(i, j int) bool {
		if tests[i].Name == tests[j].Name {
			return tests[i].ID < tests[j].ID
		}
		return tests[i].Name < tests[j].Name
	})
	return tests, nil
}

func isTestSymbol(sym store.Symbol) bool {
	return sym.Kind == "test" || strings.HasPrefix(sym.Name, "Test") || strings.HasPrefix(sym.Name, "test_")
}

type repoConfig struct {
	GoTestCmd                  string `json:"go_test_cmd"`
	PythonTestCmd              string `json:"python_test_cmd"`
	VerificationTimeoutSeconds int    `json:"verification_timeout_seconds"`
}

func loadRepoConfig(sourceDir string) repoConfig {
	if sourceDir == "" {
		return repoConfig{}
	}
	data, err := os.ReadFile(filepath.Join(sourceDir, ".svcs", "config.json"))
	if err != nil {
		return repoConfig{}
	}
	var cfg repoConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return repoConfig{}
	}
	return cfg
}

// VerifyNamespace materializes an ephemeral workspace, runs affected tests, and cleans up on both success and failure.
func VerifyNamespace(ctx context.Context, mgr *namespace.Manager, intentID string, opts VerifyOptions) (VerificationProof, error) {
	if opts.TimeoutSeconds < 0 {
		return VerificationProof{}, fmt.Errorf("%w: %d", ErrInvalidTimeout, opts.TimeoutSeconds)
	}
	cfg := loadRepoConfig(opts.SourceDir)
	timeoutSec := opts.TimeoutSeconds
	if timeoutSec == 0 {
		if cfg.VerificationTimeoutSeconds > 0 {
			timeoutSec = cfg.VerificationTimeoutSeconds
		} else {
			timeoutSec = 30
		}
	}

	affectedTests, err := FindAffectedTests(ctx, mgr, intentID)
	if err != nil {
		return VerificationProof{}, err
	}

	ws, err := MaterializeWorkspace(ctx, mgr, intentID, MaterializeOptions{
		SourceDir:         opts.SourceDir,
		TempBaseDir:       opts.TempBaseDir,
		ForceCopyFallback: opts.ForceCopyFallback,
	})
	if err != nil {
		return VerificationProof{}, err
	}
	defer func() { _ = ws.Cleanup() }()

	if len(affectedTests) == 0 {
		return VerificationProof{
			IntentID:     intentID,
			ExitCode:     0,
			OutputSHA256: hashOutput(0, ""),
		}, nil
	}

	testsByLang := make(map[string][]store.Symbol)
	testNames := make([]string, 0, len(affectedTests))
	for _, t := range affectedTests {
		testNames = append(testNames, t.Name)
		lang := detectTestLanguage(t)
		testsByLang[lang] = append(testsByLang[lang], t)
	}

	langs := make([]string, 0, len(testsByLang))
	for lang := range testsByLang {
		langs = append(langs, lang)
	}
	sort.Strings(langs)

	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	env := opts.Env
	if len(env) == 0 {
		env = sanitizedEnv()
	}

	start := time.Now()
	var combinedOut bytes.Buffer
	var cmdStrings []string
	exitCode := 0

	for _, lang := range langs {
		if exitCode != 0 {
			break
		}
		code, cmdStr, out := dispatchLanguageTests(runCtx, ws.RootDir, env, lang, testsByLang[lang], cfg)
		if cmdStr != "" {
			cmdStrings = append(cmdStrings, cmdStr)
		}
		combinedOut.WriteString(out)
		if code != 0 {
			exitCode = code
		}
	}

	outputStr := combinedOut.String()
	proof := VerificationProof{
		IntentID:     intentID,
		TestsRun:     testNames,
		Command:      strings.Join(cmdStrings, " && "),
		ExitCode:     exitCode,
		OutputSHA256: hashOutput(exitCode, outputStr),
		Output:       outputStr,
		DurationMs:   time.Since(start).Milliseconds(),
	}

	if exitCode != 0 {
		return proof, fmt.Errorf("%w: exit code %d", ErrVerificationFailed, exitCode)
	}
	return proof, nil
}

func detectTestLanguage(sym store.Symbol) string {
	switch strings.ToLower(strings.TrimSpace(sym.Language)) {
	case "go":
		return "go"
	case "python", "py":
		return "python"
	case "rust", "rs":
		return "rust"
	case "javascript", "js", "typescript", "ts":
		return "node"
	case "csharp", "c#", "cs":
		return "csharp"
	case "java":
		return "java"
	}

	switch strings.ToLower(filepath.Ext(sym.FilePath)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx":
		return "node"
	case ".cs":
		return "csharp"
	case ".java":
		return "java"
	}
	return "unknown"
}

func dispatchLanguageTests(ctx context.Context, dir string, env []string, lang string, tests []store.Symbol, cfg repoConfig) (int, string, string) {
	switch lang {
	case "go":
		if cmd := strings.TrimSpace(cfg.GoTestCmd); cmd != "" && cmd != "go test ./..." {
			return runConfiguredCommand(ctx, dir, env, cmd)
		}
		return runGoTests(ctx, dir, env, tests)
	case "python":
		if cmd := strings.TrimSpace(cfg.PythonTestCmd); cmd != "" && cmd != "pytest" {
			return runConfiguredCommand(ctx, dir, env, cmd)
		}
		return runPythonTests(ctx, dir, env, tests)
	case "rust":
		return execCommand(ctx, dir, env, "cargo", "test")
	case "node":
		return execCommand(ctx, dir, env, "npm", "test")
	case "csharp":
		return execCommand(ctx, dir, env, "dotnet", "test")
	case "java":
		if fileExists(filepath.Join(dir, "pom.xml")) {
			return execCommand(ctx, dir, env, "mvn", "test")
		}
		return execCommand(ctx, dir, env, "gradle", "test")
	default:
		return dispatchByProjectFiles(ctx, dir, env, tests, cfg)
	}
}

func dispatchByProjectFiles(ctx context.Context, dir string, env []string, tests []store.Symbol, cfg repoConfig) (int, string, string) {
	switch {
	case fileExists(filepath.Join(dir, "go.mod")):
		if cmd := strings.TrimSpace(cfg.GoTestCmd); cmd != "" && cmd != "go test ./..." {
			return runConfiguredCommand(ctx, dir, env, cmd)
		}
		return runGoTests(ctx, dir, env, tests)
	case fileExists(filepath.Join(dir, "Cargo.toml")):
		return execCommand(ctx, dir, env, "cargo", "test")
	case fileExists(filepath.Join(dir, "package.json")):
		return execCommand(ctx, dir, env, "npm", "test")
	case fileExists(filepath.Join(dir, "pom.xml")):
		return execCommand(ctx, dir, env, "mvn", "test")
	case fileExists(filepath.Join(dir, "build.gradle")) || fileExists(filepath.Join(dir, "build.gradle.kts")):
		return execCommand(ctx, dir, env, "gradle", "test")
	case fileExists(filepath.Join(dir, "pyproject.toml")) || fileExists(filepath.Join(dir, "pytest.ini")) || fileExists(filepath.Join(dir, "setup.py")):
		if cmd := strings.TrimSpace(cfg.PythonTestCmd); cmd != "" && cmd != "pytest" {
			return runConfiguredCommand(ctx, dir, env, cmd)
		}
		return runPythonTests(ctx, dir, env, tests)
	default:
		return 1, "", "unsupported test ecosystem: no matching language or project manifest"
	}
}

func runConfiguredCommand(ctx context.Context, dir string, env []string, rawCmd string) (int, string, string) {
	fields := strings.Fields(rawCmd)
	if len(fields) == 0 {
		return 1, "", "empty configured test command"
	}
	return execCommand(ctx, dir, env, fields[0], fields[1:]...)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func runGoTests(ctx context.Context, dir string, env []string, tests []store.Symbol) (int, string, string) {
	escaped := make([]string, 0, len(tests))
	pkgSet := make(map[string]bool)
	for _, t := range tests {
		escaped = append(escaped, regexp.QuoteMeta(t.Name))
		pkgDir := filepath.ToSlash(filepath.Dir(t.FilePath))
		if pkgDir == "." || pkgDir == "" {
			pkgSet["."] = true
		} else {
			pkgSet["./"+strings.TrimPrefix(pkgDir, "./")] = true
		}
	}

	pkgs := make([]string, 0, len(pkgSet))
	for p := range pkgSet {
		pkgs = append(pkgs, p)
	}
	sort.Strings(pkgs)

	runPattern := "^(" + strings.Join(escaped, "|") + ")$"
	args := append([]string{"test", "-count=1", "-run", runPattern}, pkgs...)
	return execCommand(ctx, dir, env, "go", args...)
}

func runPythonTests(ctx context.Context, dir string, env []string, tests []store.Symbol) (int, string, string) {
	names := make([]string, 0, len(tests))
	for _, t := range tests {
		names = append(names, t.Name)
	}
	expr := strings.Join(names, " or ")
	return execCommand(ctx, dir, env, "python", "-m", "pytest", "-q", "-k", expr)
}

func execCommand(ctx context.Context, dir string, env []string, name string, args ...string) (int, string, string) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	err := cmd.Run()
	cmdStr := name + " " + strings.Join(args, " ")
	if err == nil {
		return 0, cmdStr, buf.String()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), cmdStr, buf.String()
	}
	return 1, cmdStr, buf.String() + "\n" + err.Error()
}

func hashOutput(exitCode int, output string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("exit=%d\n%s", exitCode, output)))
	return hex.EncodeToString(h[:])
}

func sanitizedEnv() []string {
	allow := []string{
		"PATH", "HOME", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "TEMP", "TMP",
		"GOPATH", "GOMODCACHE", "GOCACHE", "GOTOOLCHAIN",
		"CGO_ENABLED", "CC", "CXX", "SystemRoot", "WINDIR",
		"CARGO_HOME", "RUSTUP_HOME", "PYTHONPATH", "VIRTUAL_ENV",
		"NODE_PATH", "JAVA_HOME", "DOTNET_ROOT",
	}
	var env []string
	for _, k := range allow {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}
