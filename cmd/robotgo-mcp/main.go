// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/go-vgo/robotgo/cuse/guard"
	"github.com/go-vgo/robotgo/cuse/mcpserver"
	"github.com/go-vgo/robotgo/cuse/rgdriver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type commandExecutor interface {
	mcpserver.Executor
	Close() error
}

type Dependencies struct {
	Getenv         func(string) string
	UserConfigDir  func() (string, error)
	HomeDir        func() (string, error)
	NewRoot        func() (context.Context, context.CancelFunc)
	NewDriver      func() (cuse.Driver, error)
	SelfCheck      func(cuse.Driver) error
	OpenAudit      func(string) (io.WriteCloser, error)
	NewGuard       func(guard.Config) (cuse.Gate, error)
	NewExecutor    func(cuse.Driver, cuse.Gate, cuse.ScaleConfig, []string, int, time.Duration, time.Duration, time.Duration) (commandExecutor, error)
	NewServer      func(context.Context, mcpserver.Executor) *mcp.Server
	RunServer      func(context.Context, *mcp.Server, io.Reader, io.Writer) error
	ListenLoopback func(string) (net.Listener, error)
	NewHTTPHandler func(*mcp.Server) http.Handler
}

var defaultListenLoopback = guard.ListenLoopback

type config struct {
	transport         string
	addr              string
	token             string
	maxLongEdge       int
	dryRun            bool
	stopFile          string
	auditLog          string
	protectedWindows  []string
	protectedDisable  bool
	pasteThreshold    int
	typeSettle        time.Duration
	screenshotSettle  time.Duration
	clickSettle       time.Duration
	egoAuto           bool
	egoScript         bool
	initScriptJournal bool
	scriptToken       string

	egoScriptResultTTL time.Duration
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, deps Dependencies) int {
	deps = completeDependencies(deps)
	cfg, err := parseConfig(args, deps)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	var egoRunner egoSpaceRunner
	var egoState *os.File
	if cfg.egoAuto {
		egoRunner, egoState, err = prepareEgo(&cfg, deps)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		defer egoState.Close()
	}

	rootCtx, cancel := deps.NewRoot()
	defer cancel()
	driver, err := deps.NewDriver()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := deps.SelfCheck(driver); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if cfg.dryRun {
		driver = &dryRunDriver{Driver: driver}
	}

	audit, err := deps.OpenAudit(cfg.auditLog)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer audit.Close()
	if cfg.protectedDisable {
		fmt.Fprintln(stderr, "robotgo-mcp: warning: protected window guard disabled (--protected-windows is empty)")
	}
	token := cfg.token
	if cfg.transport == "stdio" {
		randomToken := make([]byte, 32)
		if _, err := rand.Read(randomToken); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		token = hex.EncodeToString(randomToken)
	}
	gate, err := deps.NewGuard(guard.Config{Token: token, ScriptToken: cfg.scriptToken, StopFile: cfg.stopFile, Audit: audit})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	executor, err := deps.NewExecutor(driver, gate, cuse.ScaleConfig{MaxLongEdge: cfg.maxLongEdge, MaxPixels: 1920 * 1080}, cfg.protectedWindows, cfg.pasteThreshold, cfg.typeSettle, cfg.screenshotSettle, cfg.clickSettle)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	server := deps.NewServer(rootCtx, executor)
	var runErr error
	if cfg.transport == "http" {
		httpGuard, ok := gate.(*guard.Guard)
		if !ok {
			runErr = errors.New("robotgo-mcp: HTTP transport requires guard gate")
		} else {
			if cfg.egoAuto {
				space, err := egoRunner.Dedicated(egoActionGuard{httpGuard, cfg.stopFile})
				if err == nil {
					mcpserver.RegisterEgoSpace(rootCtx, server, space)
				}
				runErr = err
			}
			var scriptHandler http.Handler
			if runErr == nil && cfg.egoScript {
				var closeScript func()
				scriptHandler, closeScript, runErr = prepareEgoScript(rootCtx, cfg, deps, egoRunner, stderr)
				if closeScript != nil {
					defer closeScript()
				}
			}
			if runErr == nil {
				runErr = serveHTTP(rootCtx, cfg, httpGuard, server, scriptHandler, deps, stderr)
			}
		}
	} else {
		runErr = deps.RunServer(rootCtx, server, stdin, stdout)
	}
	closeErr := shutdown(cancel, executor.Close)
	if runErr != nil && !errors.Is(runErr, context.Canceled) {
		fmt.Fprintln(stderr, runErr)
		return 1
	}
	if closeErr != nil {
		fmt.Fprintln(stderr, closeErr)
		return 1
	}
	return 0
}

func serveHTTP(rootCtx context.Context, cfg config, g *guard.Guard, server *mcp.Server, script http.Handler, deps Dependencies, stderr io.Writer) error {
	ln, err := deps.ListenLoopback(cfg.addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	mux := http.NewServeMux()
	mux.Handle("/mcp", egoScriptRoute(deps.NewHTTPHandler(server), script))
	if _, err := fmt.Fprintln(stderr, ln.Addr()); err != nil {
		return err
	}
	return g.Serve(rootCtx, ln, mux)
}

func completeDependencies(deps Dependencies) Dependencies {
	if deps.Getenv == nil {
		deps.Getenv = os.Getenv
	}
	if deps.UserConfigDir == nil {
		deps.UserConfigDir = os.UserConfigDir
	}
	if deps.HomeDir == nil {
		deps.HomeDir = os.UserHomeDir
	}
	if deps.NewRoot == nil {
		deps.NewRoot = func() (context.Context, context.CancelFunc) {
			return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		}
	}
	if deps.NewDriver == nil {
		deps.NewDriver = func() (cuse.Driver, error) { return rgdriver.New(), nil }
	}
	if deps.SelfCheck == nil {
		deps.SelfCheck = cuse.SelfCheck
	}
	if deps.OpenAudit == nil {
		deps.OpenAudit = openAudit
	}
	if deps.NewGuard == nil {
		deps.NewGuard = func(cfg guard.Config) (cuse.Gate, error) { return guard.New(cfg) }
	}
	if deps.NewExecutor == nil {
		deps.NewExecutor = func(driver cuse.Driver, gate cuse.Gate, cfg cuse.ScaleConfig, protectedWindows []string, pasteThreshold int, typeSettle, screenshotSettle, clickSettle time.Duration) (commandExecutor, error) {
			return cuse.NewExecutor(driver, gate, cfg,
				cuse.WithProtectedWindows(protectedWindows),
				cuse.WithPasteThreshold(pasteThreshold),
				cuse.WithTypeSettle(typeSettle),
				cuse.WithScreenshotSettle(screenshotSettle),
				cuse.WithClickSettle(clickSettle),
			)
		}
	}
	if deps.NewServer == nil {
		deps.NewServer = mcpserver.NewServer
	}
	if deps.RunServer == nil {
		deps.RunServer = func(ctx context.Context, server *mcp.Server, _ io.Reader, _ io.Writer) error {
			return server.Run(ctx, &mcp.StdioTransport{})
		}
	}
	if deps.ListenLoopback == nil {
		deps.ListenLoopback = defaultListenLoopback
	}
	if deps.NewHTTPHandler == nil {
		deps.NewHTTPHandler = func(server *mcp.Server) http.Handler {
			return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, new(mcp.StreamableHTTPOptions))
		}
	}
	return deps
}

func parseConfig(args []string, deps Dependencies) (config, error) {
	cfg := config{
		transport:        "stdio",
		addr:             cmp.Or(deps.Getenv("ROBOTGO_MCP_ADDR"), "127.0.0.1:7788"),
		maxLongEdge:      1920,
		stopFile:         deps.Getenv("ROBOTGO_MCP_STOP"),
		auditLog:         deps.Getenv("ROBOTGO_MCP_AUDIT"),
		protectedWindows: append([]string(nil), cuse.DefaultProtectedWindows...),
		pasteThreshold:   cuse.DefaultPasteThreshold,
		typeSettle:       cuse.DefaultTypeSettle,
		screenshotSettle: cuse.DefaultScreenshotSettle,
		clickSettle:      cuse.DefaultClickSettle,
	}
	var protectedWindowsFlag string
	flags := flag.NewFlagSet("robotgo-mcp", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&cfg.egoAuto, "ego", false, "use a dedicated Ego browser Space (Windows loopback HTTP only)")
	flags.BoolVar(&cfg.egoScript, "ego-script", false, "allow trusted native Ego scripts with a separate bearer (requires --ego)")
	flags.BoolVar(&cfg.initScriptJournal, "init-ego-script-journal", false, "create the native script journal on first setup only (requires --ego-script)")
	flags.DurationVar(&cfg.egoScriptResultTTL, "ego-script-result-ttl", 30*time.Minute, "how long native script results stay readable, 1m to 24h (requires --ego-script)")
	flags.StringVar(&cfg.transport, "transport", cfg.transport, "MCP transport: stdio or http")
	flags.StringVar(&cfg.addr, "addr", cfg.addr, "HTTP listen address (loopback only)")
	flags.IntVar(&cfg.maxLongEdge, "max-long-edge", cfg.maxLongEdge, "maximum screenshot long edge")
	flags.BoolVar(&cfg.dryRun, "dry-run", false, "suppress input actions")
	flags.StringVar(&cfg.stopFile, "stop-file", cfg.stopFile, "emergency stop file")
	flags.StringVar(&cfg.auditLog, "audit-log", cfg.auditLog, "append-only audit log")
	flags.StringVar(&protectedWindowsFlag, "protected-windows", "", "comma-separated window title substrings to block keyboard input (empty to disable)")
	flags.IntVar(&cfg.pasteThreshold, "paste-threshold", cfg.pasteThreshold, "type text longer than this many characters is pasted via the clipboard (0 disables)")
	flags.DurationVar(&cfg.typeSettle, "type-settle", cfg.typeSettle, "minimum settle delay after focus-changing actions before type (0 disables)")
	flags.DurationVar(&cfg.screenshotSettle, "screenshot-settle", cfg.screenshotSettle, "minimum settle delay after input actions before screenshot or zoom (0 disables)")
	flags.DurationVar(&cfg.clickSettle, "click-settle", cfg.clickSettle, "minimum settle delay between a click and the next click or drag (0 disables)")
	if err := flags.Parse(args); err != nil {
		return config{}, fmt.Errorf("robotgo-mcp: %w", err)
	}
	var resultTTLSet bool
	flags.Visit(func(f *flag.Flag) {
		resultTTLSet = resultTTLSet || f.Name == "ego-script-result-ttl"
		if f.Name == "protected-windows" {
			raw := strings.TrimSpace(protectedWindowsFlag)
			if raw == "" {
				cfg.protectedWindows = []string{}
				cfg.protectedDisable = true
			} else {
				parts := strings.Split(protectedWindowsFlag, ",")
				var cleaned []string
				for _, part := range parts {
					trimmed := strings.TrimSpace(part)
					if trimmed != "" {
						cleaned = append(cleaned, trimmed)
					}
				}
				if len(cleaned) == 0 {
					cfg.protectedWindows = []string{}
					cfg.protectedDisable = true
				} else {
					cfg.protectedWindows = cleaned
					cfg.protectedDisable = false
				}
			}
		}
	})
	if cfg.pasteThreshold < 0 {
		return config{}, fmt.Errorf("robotgo-mcp: --paste-threshold must not be negative")
	}
	if cfg.typeSettle < 0 {
		return config{}, fmt.Errorf("robotgo-mcp: --type-settle must not be negative")
	}
	if cfg.screenshotSettle < 0 {
		return config{}, fmt.Errorf("robotgo-mcp: --screenshot-settle must not be negative")
	}
	if cfg.clickSettle < 0 {
		return config{}, fmt.Errorf("robotgo-mcp: --click-settle must not be negative")
	}
	if cfg.transport != "stdio" && cfg.transport != "http" {
		return config{}, fmt.Errorf("robotgo-mcp: unsupported transport %q", cfg.transport)
	}
	if cfg.transport == "http" {
		cfg.token = deps.Getenv("ROBOTGO_MCP_TOKEN")
		if len(cfg.token) < 32 {
			return config{}, fmt.Errorf("robotgo-mcp: ROBOTGO_MCP_TOKEN must be at least 32 bytes")
		}
	}
	if cfg.maxLongEdge <= 0 || cfg.maxLongEdge > 2576 {
		return config{}, fmt.Errorf("robotgo-mcp: max-long-edge must be between 1 and 2576")
	}
	if cfg.initScriptJournal && !cfg.egoScript {
		return config{}, errors.New("robotgo-mcp: --init-ego-script-journal requires --ego-script")
	}
	if resultTTLSet && !cfg.egoScript {
		return config{}, errors.New("robotgo-mcp: --ego-script-result-ttl requires --ego-script")
	}
	if cfg.egoScriptResultTTL < time.Minute || cfg.egoScriptResultTTL > 24*time.Hour {
		return config{}, errors.New("robotgo-mcp: --ego-script-result-ttl must be between 1m and 24h")
	}
	if cfg.egoScript {
		if !cfg.egoAuto {
			return config{}, errors.New("robotgo-mcp: --ego-script requires --ego")
		}
		cfg.scriptToken = deps.Getenv("ROBOTGO_EGO_SCRIPT_TOKEN")
		switch {
		case cfg.scriptToken == "":
			return config{}, errors.New("robotgo-mcp: ROBOTGO_EGO_SCRIPT_TOKEN is not set")
		case cfg.scriptToken == cfg.token:
			return config{}, errors.New("robotgo-mcp: ROBOTGO_EGO_SCRIPT_TOKEN must not match ROBOTGO_MCP_TOKEN")
		case len(cfg.scriptToken) < guard.MinTokenLen:
			return config{}, fmt.Errorf("robotgo-mcp: ROBOTGO_EGO_SCRIPT_TOKEN must be at least %d bytes", guard.MinTokenLen)
		}
	}
	if cfg.egoAuto {
		if err := checkEgoTransport(cfg); err != nil {
			return config{}, err
		}
	}
	if cfg.stopFile == "" || cfg.auditLog == "" {
		stateDir, err := stateDirectory(deps)
		if err != nil {
			return config{}, err
		}
		if cfg.stopFile == "" {
			cfg.stopFile = filepath.Join(stateDir, "STOP")
		}
		if cfg.auditLog == "" {
			cfg.auditLog = filepath.Join(stateDir, "actions.jsonl")
		}
	}
	return cfg, nil
}

func stateDirectory(deps Dependencies) (string, error) {
	if runtime.GOOS == "windows" {
		base, err := deps.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("robotgo-mcp: user config directory: %w", err)
		}
		return filepath.Join(base, "robotgo-mcp"), nil
	}
	if stateHome := deps.Getenv("XDG_STATE_HOME"); stateHome != "" {
		return filepath.Join(stateHome, "robotgo-mcp"), nil
	}
	home, err := deps.HomeDir()
	if err != nil {
		return "", fmt.Errorf("robotgo-mcp: home directory: %w", err)
	}
	return filepath.Join(home, ".local", "state", "robotgo-mcp"), nil
}

func openAudit(path string) (io.WriteCloser, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("robotgo-mcp: create audit directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("robotgo-mcp: open audit log: %w", err)
	}
	return file, nil
}

func shutdown(cancel context.CancelFunc, closeExecutor func() error) error {
	cancel()
	return closeExecutor()
}

type dryRunDriver struct {
	cuse.Driver
	mu      sync.Mutex
	text    string
	written bool
}

func (*dryRunDriver) Move(int, int) error            { return nil }
func (*dryRunDriver) Click(string, bool) error       { return nil }
func (*dryRunDriver) Toggle(string, bool) error      { return nil }
func (*dryRunDriver) KeyToggle(string, bool) error   { return nil }
func (*dryRunDriver) KeyTap(string, ...string) error { return nil }
func (*dryRunDriver) Type(string) error              { return nil }
func (*dryRunDriver) PasteKeys() error               { return nil }
func (*dryRunDriver) Scroll(int, string) error       { return nil }

func (d *dryRunDriver) WriteClipboard(text string) error {
	d.mu.Lock()
	d.text = text
	d.written = true
	d.mu.Unlock()
	return nil
}

func (d *dryRunDriver) ReadClipboard() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.written {
		return d.text, nil
	}
	return d.Driver.ReadClipboard()
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "ego-run" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		code := runEgoRun(ctx, args[1:], os.Stdin, os.Stdout, os.Stderr, egoRunEnv{Getenv: os.Getenv, ReadFile: os.ReadFile})
		stop()
		os.Exit(code)
	}
	if len(args) > 0 && args[0] == "webmail" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		code := runWebmail(ctx, args[1:], os.Stdout, os.Stderr, egoRunEnv{Getenv: os.Getenv, ReadFile: os.ReadFile})
		stop()
		os.Exit(code)
	}
	if len(args) > 0 && args[0] == "ego-script-recovery" {
		os.Exit(runEgoScriptRecovery(args[1:], os.Stdout, os.Stderr, completeDependencies(Dependencies{})))
	}
	if len(args) > 0 && args[0] == "ego-script-journal" {
		os.Exit(runEgoScriptJournal(args[1:], os.Stdout, os.Stderr, completeDependencies(Dependencies{})))
	}
	reportDPIAwareness(os.Stderr, enableDPIAwareness)
	os.Exit(run(args, os.Stdin, os.Stdout, os.Stderr, Dependencies{}))
}

// egoJournalTemp is the successor a rotation writes before installing it.
const egoJournalTemp = "native-jobs.rotate.tmp"

// egoScriptJournalRotate is replaced in tests; Windows is needed to run it.
var egoScriptJournalRotate = rotateEgoScriptJournal

// runEgoScriptJournal rotates the native-script journal offline: it archives
// native-jobs.jsonl and starts a new one that refuses every old request key.
func runEgoScriptJournal(args []string, stdout, stderr io.Writer, deps Dependencies) int {
	if len(args) != 1 || args[0] != "rotate" {
		fmt.Fprintln(stderr, "usage: robotgo-mcp ego-script-journal rotate")
		return 2
	}
	summary, err := egoScriptJournalRotate(deps)
	if err != nil {
		fmt.Fprintln(stderr, "robotgo-mcp: ego-script-journal rotate: "+strings.TrimPrefix(err.Error(), "robotgo-mcp: "))
		return 1
	}
	if _, err := fmt.Fprintln(stdout, "robotgo-mcp: native-jobs.jsonl "+summary); err != nil {
		return 1
	}
	return 0
}

func runEgoScriptRecovery(args []string, stdout, stderr io.Writer, deps Dependencies) int {
	if len(args) > 0 && args[0] == "apply" {
		flags := flag.NewFlagSet("ego-script-recovery apply", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		job := flags.String("job-id", "", "target job")
		effect := flags.String("effect-review", "", "read-only or verified")
		reason := flags.String("reason", "", "audit reason")
		confirmed := flags.Bool("confirm-ego-exited", false, "administrator attests Ego was fully exited")
		if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || strings.TrimSpace(*job) == "" || len(*job) > 128 ||
			(*effect != "read-only" && *effect != "verified") || strings.TrimSpace(*reason) == "" || len(*reason) > 256 || !*confirmed {
			fmt.Fprintln(stderr, "usage: robotgo-mcp ego-script-recovery apply --job-id <id> --effect-review <read-only|verified> --reason <reason> --confirm-ego-exited")
			return 2
		}
		if err := applyEgoScriptRecovery(*job, *effect, *reason, deps); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if _, err := fmt.Fprintln(stdout, "state=outcome_unknown fences_slot=false recovery=administrator_attestation"); err != nil {
			return 1
		}
		return 0
	}
	if len(args) != 3 || args[0] != "inspect" || args[1] != "--job-id" || strings.TrimSpace(args[2]) == "" {
		fmt.Fprintln(stderr, "usage: robotgo-mcp ego-script-recovery inspect --job-id <id>")
		return 2
	}
	state, fenced, err := inspectEgoScriptRecovery(args[2], deps)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := fmt.Fprintf(stdout, "state=%s fences_slot=%t recovery_apply=administrator_attestation_required\n%s\n", state, fenced, inspectEgoHosts()); err != nil {
		return 1
	}
	return 0
}
