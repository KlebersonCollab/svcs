package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/kleber/svcs/internal/bridge"
	"github.com/kleber/svcs/internal/graph"
	"github.com/kleber/svcs/internal/mcp"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/plugin"
	"github.com/kleber/svcs/internal/sandbox"
	"github.com/kleber/svcs/internal/store"
	"github.com/kleber/svcs/internal/ui"
)

const version = "0.1.0-dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, out io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprintln(out, "svcs — Semantic Version Control System (Git AI-Core)")
		fmt.Fprintln(out, "Usage: svcs <command> [flags]")
		fmt.Fprintln(out, "Commands: init, sync, serve, ui, status, query, verify, version, help")
		return 0
	}

	switch args[0] {
	case "init":
		return runInit(args[1:], out)
	case "sync":
		return runSync(args[1:], out)
	case "ui":
		return runUI(args[1:], out)
	case "status":
		return runStatus(args[1:], out)
	case "query":
		return runQuery(args[1:], out)
	case "verify":
		return runVerify(args[1:], out)
	case "version":
		fmt.Fprintf(out, "svcs v%s\n", version)
		return 0
	case "serve":
		return runServe(args[1:], out)
	default:
		fmt.Fprintf(out, "unknown command: %s\n", args[0])
		return 1
	}
}

func runInit(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(out)
	requireGit := fs.Bool("require-git", false, "Fail if directory is not a Git repository")
	noHooks := fs.Bool("no-hooks", false, "Skip installing default Antigravity lifecycle hooks in .agents/")
	backfillHistory := fs.Bool("backfill-history", false, "Ingest historical Git commits into SVCS ChangeSets for history_why")
	backfillLimit := fs.Int("backfill-limit", 50, "Maximum number of historical Git commits to backfill (0 = all)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	res, err := bridge.Init(context.Background(), dir, bridge.InitOptions{
		RequireGit:      *requireGit,
		NoHooks:         *noHooks,
		BackfillHistory: *backfillHistory,
		BackfillLimit:   *backfillLimit,
	})
	if err != nil {
		fmt.Fprintf(out, "init failed: %v\n", err)
		return 1
	}
	if res.BackfilledChangeSets > 0 {
		fmt.Fprintf(out, "svcs initialized: %d files, %d symbols, %d backfilled changesets (HEAD=%s)\n", res.IndexedFiles, res.IndexedSymbols, res.BackfilledChangeSets, res.HeadSHA)
		return 0
	}
	fmt.Fprintf(out, "svcs initialized: %d files, %d symbols (HEAD=%s)\n", res.IndexedFiles, res.IndexedSymbols, res.HeadSHA)
	return 0
}

func runSync(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(out)
	allowUnverified := fs.Bool("allow-unverified", false, "Allow syncing unverified ChangeSets")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	res, err := bridge.Sync(context.Background(), dir, bridge.SyncOptions{AllowUnverified: *allowUnverified})
	if err != nil {
		fmt.Fprintf(out, "sync failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "svcs synced: %d reindexed, %d committed (HEAD=%s)\n", res.ReindexedFiles, res.CommittedChangeSets, res.HeadSHA)
	return 0
}

func runUI(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	fs.SetOutput(out)
	addr := fs.String("addr", "127.0.0.1:7432", "Listen address for SVCS Cockpit UI")
	dataDir := fs.String("data-dir", ".svcs", "Directory for SVCS data and config")
	noOpen := fs.Bool("no-open", false, "Do not automatically open the browser")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.OpenSQLite(ctx, filepath.Join(*dataDir, "svcs.db"))
	if err != nil {
		fmt.Fprintf(out, "open store: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()

	mgr, err := namespace.OpenManager(ctx, filepath.Join(*dataDir, "namespaces.db"), st)
	if err != nil {
		fmt.Fprintf(out, "open namespace manager: %v\n", err)
		return 1
	}
	defer func() { _ = mgr.Close() }()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(out, "listen %s: %v\n", *addr, err)
		return 1
	}
	url := fmt.Sprintf("http://%s/", ln.Addr().String())
	fmt.Fprintf(out, "svcs cockpit listening on %s\n", url)

	if !*noOpen {
		openBrowser(url)
	}

	srv := &http.Server{
		Handler:           ui.NewHandler(*dataDir, st, mgr),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return 0
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(out, "ui server: %v\n", err)
			return 1
		}
		return 0
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func runServe(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(out)
	httpAddr := fs.String("http", "", "Listen address for MCP Streamable HTTP (e.g. 127.0.0.1:8080, or 'config' to read mcp_http_addr from .svcs/config.json); defaults to stdio")
	dataDir := fs.String("data-dir", ".svcs", "Directory for SVCS SQLite graph and namespace stores")
	repoDir := fs.String("repo-dir", ".", "Repository root directory for namespace.verify workspaces")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *httpAddr == "config" {
		*httpAddr = loadMCPHTTPAddrFromConfig(*dataDir)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.OpenSQLite(ctx, filepath.Join(*dataDir, "svcs.db"))
	if err != nil {
		fmt.Fprintf(out, "open store: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()

	mgr, err := namespace.OpenManager(ctx, filepath.Join(*dataDir, "namespaces.db"), st)
	if err != nil {
		fmt.Fprintf(out, "open namespace manager: %v\n", err)
		return 1
	}
	defer func() { _ = mgr.Close() }()

	plugins := startConfiguredPlugins(ctx, *dataDir)
	defer func() {
		for _, host := range plugins {
			_ = host.Close()
		}
	}()

	hist := mcp.NewGraphHistoryProvider(st, filepath.Join(*dataDir, "svcs.db"))
	srv := mcp.NewServerWithOptions(st, mgr, hist, mcp.ServerOptions{
		RepoDir: *repoDir,
		Plugins: plugins,
	})
	if *httpAddr == "" {
		if err := srv.ServeStdio(ctx, os.Stdin, out); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(out, "serve stdio: %v\n", err)
			return 1
		}
		return 0
	}

	ln, err := net.Listen("tcp", *httpAddr)
	if err != nil {
		fmt.Fprintf(out, "listen %s: %v\n", *httpAddr, err)
		return 1
	}
	fmt.Fprintf(out, "svcs mcp listening on http://%s/mcp\n", ln.Addr().String())

	httpSrv := &http.Server{
		Handler:           mcp.NewStreamableHTTPHandler(srv),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpSrv.Serve(ln)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		return 0
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(out, "serve http: %v\n", err)
			return 1
		}
		return 0
	}
}

func loadConfigFromDataDir(dataDir string) ui.Config {
	cfg := ui.DefaultConfig()
	raw, err := os.ReadFile(filepath.Join(dataDir, "config.json"))
	if err != nil {
		return cfg
	}
	var parsed ui.Config
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return cfg
	}
	if parsed.MCPHTTPAddr != "" {
		cfg.MCPHTTPAddr = parsed.MCPHTTPAddr
	}
	cfg.Plugins = parsed.Plugins
	return cfg
}

func loadMCPHTTPAddrFromConfig(dataDir string) string {
	return loadConfigFromDataDir(dataDir).MCPHTTPAddr
}

func startConfiguredPlugins(ctx context.Context, dataDir string) map[string]*plugin.Host {
	cfg := loadConfigFromDataDir(dataDir)
	if len(cfg.Plugins) == 0 {
		return nil
	}
	hosts := make(map[string]*plugin.Host, len(cfg.Plugins))
	for _, p := range cfg.Plugins {
		if p.Name == "" || p.Command == "" {
			continue
		}
		host, err := plugin.Start(ctx, p.Command, p.Args...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "svcs: start plugin %s: %v\n", p.Name, err)
			continue
		}
		hosts[p.Name] = host
	}
	return hosts
}

type statusBridgeState struct {
	LastSyncedSHA   string `json:"last_synced_sha,omitempty"`
	LastChangeSetID string `json:"last_changeset_id,omitempty"`
}

type statusReport struct {
	DataDir        string                `json:"data_dir"`
	GitHead        string                `json:"git_head,omitempty"`
	GitDirty       bool                  `json:"git_dirty"`
	BridgeState    *statusBridgeState    `json:"bridge_state,omitempty"`
	InSyncWithHead *bool                 `json:"in_sync_with_head,omitempty"`
	Namespaces     []namespace.Namespace `json:"namespaces"`
}

func runStatus(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(out)
	dataDir := fs.String("data-dir", ".svcs", "Directory for SVCS data and config")
	jsonOut := fs.Bool("json", false, "Output status as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	ctx := context.Background()
	st, err := store.OpenSQLite(ctx, filepath.Join(*dataDir, "svcs.db"))
	if err != nil {
		fmt.Fprintf(out, "open store: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()

	mgr, err := namespace.OpenManager(ctx, filepath.Join(*dataDir, "namespaces.db"), st)
	if err != nil {
		fmt.Fprintf(out, "open namespace manager: %v\n", err)
		return 1
	}
	defer func() { _ = mgr.Close() }()

	namespaces, err := mgr.List(ctx)
	if err != nil {
		fmt.Fprintf(out, "list namespaces: %v\n", err)
		return 1
	}
	if namespaces == nil {
		namespaces = []namespace.Namespace{}
	}

	report := statusReport{
		DataDir:    *dataDir,
		Namespaces: namespaces,
	}

	if raw, err := os.ReadFile(filepath.Join(*dataDir, "bridge_state.json")); err == nil {
		var bs statusBridgeState
		if json.Unmarshal(raw, &bs) == nil {
			report.BridgeState = &bs
		}
	}

	repoDir := filepath.Dir(*dataDir)
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); err == nil {
		if headBytes, err := exec.Command("git", "-C", repoDir, "rev-parse", "HEAD").Output(); err == nil {
			report.GitHead = strings.TrimSpace(string(headBytes))
		}
		if statusBytes, err := exec.Command("git", "-C", repoDir, "status", "--porcelain").Output(); err == nil {
			report.GitDirty = len(strings.TrimSpace(string(statusBytes))) > 0
		}
	}

	if report.BridgeState != nil && report.GitHead != "" {
		inSync := report.BridgeState.LastSyncedSHA == report.GitHead
		report.InSyncWithHead = &inSync
	}

	if *jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return 0
	}

	fmt.Fprintf(out, "svcs status (data-dir: %s)\n", report.DataDir)
	if report.GitHead != "" {
		fmt.Fprintf(out, "Git HEAD: %s (dirty=%v)\n", report.GitHead, report.GitDirty)
	}
	if report.BridgeState != nil {
		syncLabel := "unknown"
		if report.InSyncWithHead != nil {
			if *report.InSyncWithHead {
				syncLabel = "in-sync"
			} else {
				syncLabel = "behind"
			}
		}
		fmt.Fprintf(out, "Bridge: last_synced_sha=%s last_changeset_id=%s (%s)\n",
			report.BridgeState.LastSyncedSHA, report.BridgeState.LastChangeSetID, syncLabel)
	} else {
		fmt.Fprintln(out, "Bridge: no bridge_state.json")
	}
	fmt.Fprintf(out, "Open Intent Namespaces (%d):\n", len(report.Namespaces))
	for _, ns := range report.Namespaces {
		fmt.Fprintf(out, "  - %s (base=%s, created=%s)\n", ns.IntentID, ns.BaseChangeSetID, ns.CreatedAt)
	}
	return 0
}

func runQuery(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("query", flag.ContinueOnError)
	fs.SetOutput(out)
	dataDir := fs.String("data-dir", ".svcs", "Directory for SVCS data and config")
	depth := fs.Int("depth", 1, "Graph traversal depth (0..10)")
	jsonOut := fs.Bool("json", false, "Output subgraph as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(out, "usage: svcs query [--data-dir DIR] [--depth N] [--json] <symbol>")
		return 2
	}
	symbol := fs.Arg(0)

	ctx := context.Background()
	st, err := store.OpenSQLite(ctx, filepath.Join(*dataDir, "svcs.db"))
	if err != nil {
		fmt.Fprintf(out, "open store: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()

	sub, err := graph.Query(ctx, st, symbol, *depth)
	if err != nil {
		fmt.Fprintf(out, "query failed: %v\n", err)
		return 1
	}

	if *jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(sub)
		return 0
	}

	fmt.Fprintf(out, "Roots (%d): %s\n", len(sub.RootIDs), strings.Join(sub.RootIDs, ", "))
	fmt.Fprintf(out, "Symbols (%d):\n", len(sub.Symbols))
	for _, s := range sub.Symbols {
		fmt.Fprintf(out, "  - %s [%s] %s (%s:%d-%d)\n", s.ID, s.Kind, s.Name, s.FilePath, s.StartLine, s.EndLine)
	}
	fmt.Fprintf(out, "Edges (%d):\n", len(sub.Edges))
	for _, e := range sub.Edges {
		fmt.Fprintf(out, "  - %s -[%s]-> %s\n", e.FromID, e.Kind, e.ToID)
	}
	return 0
}

func runVerify(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(out)
	dataDir := fs.String("data-dir", ".svcs", "Directory for SVCS data and config")
	sourceDir := fs.String("source-dir", ".", "Repository root directory for materialized workspace")
	timeout := fs.Int("timeout", 30, "Verification timeout in seconds")
	jsonOut := fs.Bool("json", false, "Output verification proof as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(out, "usage: svcs verify [--data-dir DIR] [--source-dir DIR] [--timeout SEC] [--json] <intent_id>")
		return 2
	}
	intentID := fs.Arg(0)

	ctx := context.Background()
	st, err := store.OpenSQLite(ctx, filepath.Join(*dataDir, "svcs.db"))
	if err != nil {
		fmt.Fprintf(out, "open store: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()

	mgr, err := namespace.OpenManager(ctx, filepath.Join(*dataDir, "namespaces.db"), st)
	if err != nil {
		fmt.Fprintf(out, "open namespace manager: %v\n", err)
		return 1
	}
	defer func() { _ = mgr.Close() }()

	proof, verifyErr := sandbox.VerifyNamespace(ctx, mgr, intentID, sandbox.VerifyOptions{
		SourceDir:      *sourceDir,
		TimeoutSeconds: *timeout,
	})
	if verifyErr != nil && !errors.Is(verifyErr, sandbox.ErrVerificationFailed) {
		fmt.Fprintf(out, "verify failed: %v\n", verifyErr)
		return 1
	}

	if *jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(proof)
	} else {
		fmt.Fprintf(out, "Intent: %s\n", proof.IntentID)
		fmt.Fprintf(out, "ExitCode: %d\n", proof.ExitCode)
		fmt.Fprintf(out, "DurationMs: %d\n", proof.DurationMs)
		fmt.Fprintf(out, "TestsRun (%d): %s\n", len(proof.TestsRun), strings.Join(proof.TestsRun, ", "))
		fmt.Fprintf(out, "OutputSHA256: %s\n", proof.OutputSHA256)
		if verifyErr != nil {
			fmt.Fprintf(out, "verify failed: %v\n", verifyErr)
		}
	}

	if verifyErr != nil {
		return 1
	}
	return 0
}
