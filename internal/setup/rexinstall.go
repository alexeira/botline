package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	blockBegin = "-- botline: begin"
	blockEnd   = "-- botline: end"

	DefaultKey = "ctrl+a>b"
	actionName = "open_botline"
)

// ResumeFlags are the flags the panel passes to itself when Rex restarts it
// (see resumeArgs in cmd/botline). A trust rule refuses a program started
// with a flag it does not list, so this list and resumeArgs move together.
var ResumeFlags = []string{"--panel", "--bots", "--state", "--target"}

// RexPaths returns the Rex config file and the directory require reads from.
// Rex takes REX_CONFIG when it is set, and rex/init.lua in the config
// directory otherwise.
func RexPaths(getenv func(string) string) (dir, initPath string, err error) {
	if p := getenv("REX_CONFIG"); p != "" {
		abs, err := filepath.Abs(p)
		return filepath.Dir(abs), abs, err
	}
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", err
		}
		base = filepath.Join(home, ".config")
	}
	dir = filepath.Join(base, "rex")
	return dir, filepath.Join(dir, "init.lua"), nil
}

func luaString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range []byte(s) {
		switch {
		case r == '\\' || r == '"':
			b.WriteByte('\\')
			b.WriteByte(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\%03d`, r)
		default:
			b.WriteByte(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// ActionLua is the content of botline.lua.
func ActionLua(bin string) string {
	var flags []string
	for _, f := range ResumeFlags {
		flags = append(flags, fmt.Sprintf(`[%s] = { "keep", values = 1 }`, luaString(f)))
	}
	return `local botline = ` + luaString(bin) + `

rex.action{
  name = "open_botline",
  title = "Open botline",
  keywords = "bots grok",
  run = function(ctx, args)
    local layout = rex.layout.block{
      flavor = "com.superlogical.terminal.shell",
      label = "bots-panel",
      options = { command = { botline, "--target", ctx.block_id } },
    }
    local split, err = rex.call("session.new_split", {
      session_id = ctx.session_id,
      anchor_id = ctx.block_id,
      direction = "horizontal",
      side = "after",
      ratio = 0.6,
      focus = true,
      layout = layout,
    })
    if split == nil then error(err, 0) end
    return split
  end,
}

rex.set("resume.trust.botline", {
  command = { botline },
  flags = { ` + strings.Join(flags, ", ") + ` },
})
`
}

const requireLine = `pcall(require, "botline")`

var (
	requireRe = regexp.MustCompile(`(?:pcall\s*\(\s*require\s*,\s*|require\s*\(?\s*)["']botline["']`)
	bindRe    = regexp.MustCompile(`rex\.bind\s*\([^)]*["']` + actionName + `["']`)
)

// code returns the lines that are not whole-line comments.
func code(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		if !strings.HasPrefix(strings.TrimSpace(l), "--") {
			b.WriteString(l)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// initBlock returns the lines botline owns in init.lua. A require or a
// binding the user already wrote outside the block is not repeated.
func initBlock(outside []string, key string) []string {
	src := code(outside)
	var body []string
	if !requireRe.MatchString(src) {
		// pcall: when botline.lua is missing (an init.lua synced from another
		// machine), a plain require stops Rex from loading the rest of init.lua.
		body = append(body, requireLine)
	}
	if !bindRe.MatchString(src) {
		body = append(body, "rex.bind("+luaString(key)+`, "`+actionName+`")`)
	}
	if len(body) == 0 {
		return nil
	}
	return append(append([]string{blockBegin}, body...), blockEnd)
}

// UpdateInit puts the botline block in the content of init.lua: it replaces
// the block that is there, or appends one. It returns the new content and
// whether it differs from the old.
func UpdateInit(content, key string) (string, bool, error) {
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	if content == "" {
		lines = nil
	}
	begin, end := -1, -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case blockBegin:
			if begin < 0 {
				begin = i
			}
		case blockEnd:
			if begin >= 0 && end < 0 {
				end = i
			}
		}
	}
	if begin >= 0 && end < 0 {
		return "", false, fmt.Errorf("init.lua has %q without %q; fix it by hand", blockBegin, blockEnd)
	}
	var out []string
	if begin < 0 {
		block := initBlock(lines, key)
		if block == nil {
			return content, false, nil
		}
		out = append(out, lines...)
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, block...)
	} else {
		outside := append(append([]string{}, lines[:begin]...), lines[end+1:]...)
		block := initBlock(outside, key)
		out = append(out, lines[:begin]...)
		out = append(out, block...)
		out = append(out, lines[end+1:]...)
	}
	updated := strings.Join(out, "\n")
	if updated != "" {
		updated += "\n"
	}
	return updated, updated != content, nil
}

type RexInstallOptions struct {
	Key   string
	Print bool
	// Bin is the binary the action runs; empty means BinaryPath().
	Bin string
	// Dir and InitPath come from RexPaths.
	Dir, InitPath string
	Rex           Rex
	Out           io.Writer
}

func RexInstall(o RexInstallOptions) error {
	if o.Key == "" {
		o.Key = DefaultKey
	}
	if o.Bin == "" {
		bin, err := BinaryPath()
		if err != nil {
			return err
		}
		o.Bin = bin
	}
	if !filepath.IsAbs(o.Bin) {
		return fmt.Errorf("the botline path %q is not absolute", o.Bin)
	}
	actionPath := filepath.Join(o.Dir, "botline.lua")
	action := ActionLua(o.Bin)

	var old []byte
	if path, err := target(o.InitPath); err != nil {
		return err
	} else if data, err := os.ReadFile(path); err == nil {
		old = data
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	updated, changed, err := UpdateInit(string(old), o.Key)
	if err != nil {
		return err
	}

	if o.Print {
		fmt.Fprintf(o.Out, "-- %s\n%s\n", actionPath, action)
		if !changed {
			fmt.Fprintf(o.Out, "-- %s: no change; it already loads botline and binds %s\n", o.InitPath, actionName)
			return nil
		}
		fmt.Fprintf(o.Out, "-- %s: this block would be added or replaced\n%s\n", o.InitPath, blockOf(updated))
		return nil
	}

	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return err
	}
	if err := writeAtomic(actionPath, []byte(action), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(o.Out, "Wrote %s (runs %s).\n", actionPath, o.Bin)
	if changed {
		perm := os.FileMode(0o644)
		if path, err := target(o.InitPath); err == nil {
			if info, err := os.Stat(path); err == nil {
				perm = info.Mode().Perm()
			}
		}
		if err := writeAtomic(o.InitPath, []byte(updated), perm); err != nil {
			return err
		}
		fmt.Fprintf(o.Out, "Updated %s (the block between %q and %q).\n", o.InitPath, blockBegin, blockEnd)
	} else {
		fmt.Fprintf(o.Out, "%s already loads botline and binds %s.\n", filepath.Base(o.InitPath), actionName)
	}

	if o.Rex.Path == "" {
		fmt.Fprintln(o.Out, "rex is not on PATH, so the config was not checked. Run: rex config check && rex config reload")
		return nil
	}
	out, err := o.Rex.Run("config", "check", o.InitPath)
	report := parseRexReport(string(out))
	for _, p := range report.problems {
		fmt.Fprintf(o.Out, "  %s\n", p)
	}
	if err != nil || report.rule == nil {
		switch {
		case report.rule != nil:
			fmt.Fprintln(o.Out, "Rex lists the botline resume rule:")
			fmt.Fprint(o.Out, indent(strings.Join(report.rule, "\n")))
		case len(report.problems) == 0:
			fmt.Fprintf(o.Out, "rex config check:\n%s", indent(string(out)))
		}
		if report.rule == nil {
			fmt.Fprintln(o.Out, "Rex lists no botline resume rule.")
		}
		return fmt.Errorf("rex config check did not accept the botline resume rule (see above)")
	}
	if report.flagsKept >= 0 {
		fmt.Fprintf(o.Out, "✓ Rex accepts the botline resume rule (%d flags kept).\n", report.flagsKept)
	} else {
		fmt.Fprintln(o.Out, "✓ Rex accepts the botline resume rule.")
	}
	fmt.Fprintln(o.Out, "Next: rex config reload")
	return nil
}

func blockOf(content string) string {
	i := strings.Index(content, blockBegin)
	j := strings.Index(content, blockEnd)
	if i < 0 || j < i {
		return ""
	}
	return content[i : j+len(blockEnd)]
}

func indent(s string) string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return ""
	}
	return "  " + strings.ReplaceAll(s, "\n", "\n  ") + "\n"
}
