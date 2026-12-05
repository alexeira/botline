package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexeira/botline/internal/cli"
	"github.com/alexeira/botline/internal/clipwatch"
	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/handoff"
	"github.com/alexeira/botline/internal/rexenv"
	"github.com/alexeira/botline/internal/server"
	"github.com/alexeira/botline/internal/setup"
	"github.com/alexeira/botline/internal/store"
	"github.com/alexeira/botline/internal/ui"
)

// version is set at release time with -X main.version=...; "dev" falls back
// to the module version Go records for `go install ...@vX.Y.Z`.
var version = "dev"

func resolveVersion(injected string, info func() (*debug.BuildInfo, bool)) string {
	if injected != "dev" {
		return injected
	}
	if bi, ok := info(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return injected
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Println("botline", resolveVersion(version, debug.ReadBuildInfo))
		return
	}
	if len(os.Args) > 1 && cli.IsCommand(os.Args[1]) {
		os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	if err := runPanel(); err != nil {
		fmt.Fprintln(os.Stderr, "botline:", err)
		os.Exit(1)
	}
}

func runPanel() error {
	panel := flag.String("panel", "", "panel id; its history survives a Rex restart")
	botsPath := flag.String("bots", "", "path to bots.json (default ~/.config/botline/bots.json)")
	stateDir := flag.String("state", "", "state directory (default ~/.local/state/botline)")
	target := flag.String("target", "", "Rex block of the agent beside the panel, where s sends a thread")
	flag.StringVar(target, "claude", "", "old name of --target")
	flag.Usage = func() { fmt.Fprint(flag.CommandLine.Output(), cli.Usage) }
	flag.Parse()

	if *botsPath == "" {
		p, err := config.DefaultPath()
		if err != nil {
			return err
		}
		*botsPath = p
	}
	bots, err := config.Load(*botsPath)
	if err != nil {
		return err
	}

	preload, err := preloaded(flag.Args())
	if err != nil {
		return err
	}

	if *panel == "" {
		*panel = "p-" + time.Now().Format("20060102-150405") + "-" + randomSuffix()
	}
	if strings.ContainsAny(*panel, `/\`) || *panel == "." || *panel == ".." {
		return errors.New("--panel can't contain path separators")
	}
	if *stateDir == "" {
		if *stateDir, err = cli.DefaultStateDir(); err != nil {
			return err
		}
	}
	db, err := store.Open(filepath.Join(*stateDir, "events.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	journal := db.Panel(*panel)
	entries, lastSeq, err := journal.Since(0)
	if err != nil {
		return err
	}
	evs := make([]eventlog.Event, len(entries))
	for i, e := range entries {
		evs[i] = e.Event
	}

	exe, err := setup.BinaryPath()
	if err != nil {
		return err
	}
	absBots, _ := filepath.Abs(*botsPath)
	absState, _ := filepath.Abs(*stateDir)
	resume := resumeArgs(exe, *panel, absBots, absState, *target)
	cwd, _ := os.Getwd()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	replyURL, serving, err := servedIfConfigured(ctx, db)
	if err != nil {
		return err
	}

	m := ui.New(ui.Options{
		Bots:       bots,
		Log:        journal,
		LastSeq:    lastSeq,
		State:      eventlog.Replay(evs),
		Preload:    preload,
		Origin:     rexenv.Origin(ctx),
		Resume:     &tea.ProgramResume{Args: resume, Dir: cwd},
		Client:     &http.Client{Timeout: 15 * time.Second},
		Clips:      clipwatch.Watch(ctx),
		Target:     *target,
		Run:        handoff.Rex,
		Foreground: handoff.RexAgent,
		ReplyURL:   replyURL,
		Serving:    serving,
	})
	_, err = tea.NewProgram(m).Run()
	return err
}

// resumeArgs is how Rex restarts the panel. Every flag here must be in
// setup.ResumeFlags, which the resume trust rule of `botline rex install` lists.
func resumeArgs(exe, panel, bots, state, target string) []string {
	args := []string{exe, "--panel", panel, "--bots", bots, "--state", state}
	if target != "" {
		args = append(args, "--target", target)
	}
	return args
}

// servedIfConfigured starts the reply server when server.json exists. The
// panel opens even when it can't listen yet; the UI shows why.
func servedIfConfigured(ctx context.Context, db *store.Store) (string, <-chan string, error) {
	path, err := config.DefaultServerPath()
	if err != nil || !fileExists(path) {
		return "", nil, err
	}
	cfg, err := config.LoadServer(path)
	if err != nil {
		return "", nil, err
	}
	return server.URL(cfg), serveReplies(ctx, db, cfg, retryServeEvery), nil
}

func preloaded(args []string) (*string, error) {
	if len(args) > 0 {
		s := strings.Join(args, " ")
		return &s, nil
	}
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice != 0 {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	if err != nil {
		return nil, err
	}
	s := strings.TrimRight(string(data), "\n")
	if s == "" {
		return nil, nil
	}
	return &s, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func randomSuffix() string {
	b := make([]byte, 3)
	rand.Read(b)
	return hex.EncodeToString(b)
}
