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
	"syscall"
	"time"

	"github.com/kleber/svcs/internal/bridge"
	"github.com/kleber/svcs/internal/mcp"
	"github.com/kleber/svcs/internal/namespace"
	"github.com/kleber/svcs/internal/plugin"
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
		fmt.Fprintln(out, "Commands: init, sync, serve, ui, version, help")
		return 0
	}

	switch args[0] {
	case "init":
		return runInit(args[1:], out)
	case "sync":
		return runSync(args[1:], out)
	case "ui":
		return runUI(args[1:], out)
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
		RequireGit: *requireGit,
		NoHooks:    *noHooks,
	})
	if err != nil {
		fmt.Fprintf(out, "init failed: %v\n", err)
		return 1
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
