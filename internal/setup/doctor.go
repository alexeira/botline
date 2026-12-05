package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/server"
)

type Status string

const (
	OK   Status = "✓"
	Fail Status = "✗"
	Warn Status = "!"
)

type Check struct {
	Status Status
	Msg    string
	Fix    string
}

type DoctorOptions struct {
	BotsPath, ServerPath string
	// Dir and InitPath come from RexPaths.
	Dir, InitPath string
	Rex           Rex
	Getenv        func(string) string
	// Backend reports the clipboard backend the watcher uses.
	Backend func() (string, error)
	// Probe says whether something accepts connections on the reply server's
	// address, and whether that is a botline that takes the token.
	Probe func(config.Server) (listening, botline bool)
	// Self is the running binary; it defaults to os.Executable.
	Self func() (string, error)
	Out  io.Writer
}

// Doctor prints one line per check and reports whether none failed. It
// reads the config files but never prints their content: not the key, not
// the token.
func Doctor(o DoctorOptions) bool {
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	if o.Self == nil {
		o.Self = os.Executable
	}
	if o.Probe == nil {
		o.Probe = probe
	}
	var checks []Check
	checks = append(checks, o.checkRex()...)
	checks = append(checks, o.checkPath())
	checks = append(checks, o.checkBots()...)
	checks = append(checks, o.checkServer()...)
	checks = append(checks, o.checkAction()...)
	checks = append(checks, o.checkClipboard())

	ok := true
	for _, c := range checks {
		fmt.Fprintf(o.Out, "%s %s\n", c.Status, c.Msg)
		if c.Fix != "" && c.Status != OK {
			fmt.Fprintf(o.Out, "    fix: %s\n", c.Fix)
		}
		if c.Status == Fail {
			ok = false
		}
	}
	return ok
}

func (o DoctorOptions) checkRex() []Check {
	var out []Check
	if o.Rex.Path == "" {
		out = append(out, Check{Fail, "rex is not on PATH", "install Rex from https://www.superlogical.com/rex and open a new shell"})
	} else {
		version := "version unknown"
		if data, err := o.Rex.Run("version"); err == nil {
			if first, _, _ := strings.Cut(strings.TrimSpace(string(data)), "\n"); first != "" {
				version = first
			}
		}
		out = append(out, Check{OK, fmt.Sprintf("rex on PATH: %s (%s)", version, o.Rex.Path), ""})
	}
	if o.Getenv("REX_BLOCK") == "" {
		out = append(out, Check{Warn, "not running inside Rex (REX_BLOCK is not set)", "run botline doctor from a Rex pane to check the panel's environment"})
	} else {
		out = append(out, Check{OK, "running inside Rex", ""})
	}
	return out
}

// describe keeps a parse error from echoing file content: a JSON syntax
// error names the offending character, which may be part of a key.
func describe(err error) string {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syn):
		return fmt.Sprintf("is not valid JSON (near byte %d)", syn.Offset)
	case errors.As(err, &typ):
		return fmt.Sprintf("has the wrong type for %q", typ.Field)
	}
	return err.Error()
}

func modeProblem(path string) (missing bool, mode os.FileMode, err error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	return false, info.Mode().Perm(), nil
}

func (o DoctorOptions) checkBots() []Check {
	missing, mode, err := modeProblem(o.BotsPath)
	switch {
	case missing:
		return []Check{{Fail, "bots.json not found at " + o.BotsPath, "run: botline init"}}
	case err != nil:
		return []Check{{Fail, "bots.json: " + err.Error(), ""}}
	case mode&0o077 != 0:
		return []Check{{Fail, fmt.Sprintf("bots.json has mode %o, which other users can read", mode), "run: chmod 600 " + o.BotsPath}}
	}
	out := []Check{{OK, "bots.json exists with mode 600: " + o.BotsPath, ""}}
	bots, err := config.Load(o.BotsPath)
	if err != nil {
		return append(out, Check{Fail, "bots.json " + describe(err), "edit bots.json, or run `botline init --force`, which replaces the whole file"})
	}
	hooks := 0
	for _, b := range bots {
		if b.Via == "" {
			hooks++
		}
	}
	return append(out, Check{OK, fmt.Sprintf("bots.json loads: bots %d, with a webhook %d (https or loopback)", len(bots), hooks), ""})
}

func (o DoctorOptions) checkServer() []Check {
	missing, mode, err := modeProblem(o.ServerPath)
	switch {
	case missing:
		return []Check{{OK, "server.json not set up (optional: only a bot on another machine needs the reply server)", ""}}
	case err != nil:
		return []Check{{Fail, "server.json: " + err.Error(), ""}}
	case mode&0o077 != 0:
		return []Check{{Fail, fmt.Sprintf("server.json has mode %o, which other users can read", mode), "run: chmod 600 " + o.ServerPath}}
	}
	out := []Check{{OK, "server.json exists with mode 600: " + o.ServerPath, ""}}
	cfg, err := config.LoadServer(o.ServerPath)
	if err != nil {
		return append(out, Check{Fail, "server.json " + describe(err), "delete it and run: botline serve --init --listen <ip>:7298"})
	}
	host, _, _ := net.SplitHostPort(cfg.Listen)
	ip := net.ParseIP(host)
	switch {
	case ip.IsLoopback():
		out = append(out, Check{Warn, "reply server address " + cfg.Listen + " is this machine only; a bot on another machine cannot reach it", "listen on the Tailscale or private IP"})
	default:
		out = append(out, Check{OK, "reply server address " + cfg.Listen + " is private", ""})
	}
	listening, ours := o.Probe(cfg)
	switch {
	case ours:
		out = append(out, Check{OK, "reply server answers on " + server.URL(cfg), ""})
	case listening:
		out = append(out, Check{Warn, "something else answers on " + cfg.Listen + " and it is not this botline", "free the port or change listen in server.json"})
	default:
		out = append(out, Check{OK, "no reply server runs on " + cfg.Listen + " now (the first open panel starts it)", ""})
	}
	return out
}

func probe(cfg config.Server) (listening, botline bool) {
	conn, err := net.DialTimeout("tcp", cfg.Listen, time.Second)
	if err != nil {
		return false, false
	}
	conn.Close()
	return true, server.Ping(cfg)
}

var actionRe = regexp.MustCompile(`name\s*=\s*["']` + actionName + `["']`)

var binRe = regexp.MustCompile(`(?m)^local botline = "((?:[^"\\]|\\.)*)"`)

func luaUnquote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			if s[i] == 'n' {
				b.WriteByte('\n')
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (o DoctorOptions) checkAction() []Check {
	var out []Check
	actionPath := filepath.Join(o.Dir, "botline.lua")
	data, err := os.ReadFile(actionPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		out = append(out, Check{Fail, "Rex action file not found: " + actionPath, "run: botline rex install"})
	case err != nil:
		out = append(out, Check{Fail, "Rex action file: " + err.Error(), ""})
	default:
		m := binRe.FindSubmatch(data)
		if m == nil {
			if actionRe.Match(data) {
				out = append(out, Check{Warn, actionPath + " builds the botline path at run time, so doctor cannot check it", "run: botline rex install"})
			} else {
				out = append(out, Check{Fail, actionPath + " does not name a botline binary", "run: botline rex install"})
			}
			break
		}
		bin := luaUnquote(string(m[1]))
		info, err := os.Stat(bin)
		switch {
		case err != nil:
			out = append(out, Check{Fail, "the Rex action runs " + bin + ", which does not exist", "run: botline rex install"})
		case info.IsDir() || info.Mode().Perm()&0o111 == 0:
			out = append(out, Check{Fail, "the Rex action runs " + bin + ", which is not an executable file", "run: botline rex install"})
		default:
			out = append(out, Check{OK, "Rex action file points to " + bin, ""})
		}
	}

	init, err := os.ReadFile(o.InitPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		out = append(out, Check{Fail, "Rex config not found: " + o.InitPath, "run: botline rex install"})
	case err != nil:
		out = append(out, Check{Fail, "Rex config: " + err.Error(), ""})
	default:
		src := code(strings.Split(string(init), "\n"))
		switch {
		case !requireRe.MatchString(src):
			out = append(out, Check{Fail, o.InitPath + ` does not load botline (pcall(require, "botline"))`, "run: botline rex install"})
		case !bindRe.MatchString(src):
			out = append(out, Check{Warn, "init.lua loads botline but binds no key to " + actionName, "run: botline rex install, or bind it yourself with rex.bind"})
		default:
			out = append(out, Check{OK, `init.lua loads botline and binds ` + actionName, ""})
		}
	}
	return out
}

func (o DoctorOptions) checkClipboard() Check {
	if o.Backend == nil {
		return Check{Warn, "clipboard backend not checked", ""}
	}
	name, err := o.Backend()
	if err != nil {
		return Check{Warn, "no clipboard backend: " + err.Error(), "the panel still works; paste text into it by hand"}
	}
	return Check{OK, "clipboard backend: " + name, ""}
}

// checkPath finds the first botline on PATH and compares it with the running
// binary. A stale copy earlier on PATH runs instead of this one.
func (o DoctorOptions) checkPath() Check {
	self, err := o.Self()
	if err != nil {
		return Check{Warn, "cannot find the running botline: " + err.Error(), ""}
	}
	selfInfo, err := os.Stat(self)
	if err != nil {
		return Check{Warn, "cannot read the running botline: " + err.Error(), ""}
	}
	first := ""
	for _, dir := range filepath.SplitList(o.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		path := filepath.Join(dir, "botline")
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		if os.SameFile(selfInfo, info) {
			if first == "" {
				return Check{OK, "botline on PATH is this binary: " + path, ""}
			}
			return Check{Warn, "another botline comes first on PATH: " + first, "remove " + first + ", or put " + dir + " before " + filepath.Dir(first) + " in PATH"}
		}
		if first == "" {
			first = path
		}
	}
	if first != "" {
		return Check{Warn, "another botline comes first on PATH: " + first, "remove " + first + ", or put the directory of " + self + " before " + filepath.Dir(first) + " in PATH"}
	}
	return Check{Warn, "this botline is not on PATH: " + self, "add its directory to PATH, or install botline with brew"}
}
