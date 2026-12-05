package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type rexEnv struct {
	dir, init string
	out       *bytes.Buffer
	calls     [][]string
	checkErr  error
}

func newRexEnv(t *testing.T) *rexEnv {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "rex")
	return &rexEnv{dir: dir, init: filepath.Join(dir, "init.lua"), out: &bytes.Buffer{}}
}

func (e *rexEnv) opts(print bool) RexInstallOptions {
	return RexInstallOptions{
		Bin: "/opt/homebrew/bin/botline", Dir: e.dir, InitPath: e.init, Print: print, Out: e.out,
		Rex: Rex{Path: "/usr/bin/rex", Run: func(args ...string) ([]byte, error) {
			e.calls = append(e.calls, args)
			return []byte("path: " + e.init + "\nerrors: 0\n"), e.checkErr
		}},
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRexInstallCreatesBothFilesAndChecksTheConfig(t *testing.T) {
	e := newRexEnv(t)
	if err := RexInstall(e.opts(false)); err != nil {
		t.Fatal(err)
	}
	action := read(t, filepath.Join(e.dir, "botline.lua"))
	for _, want := range []string{`local botline = "/opt/homebrew/bin/botline"`, `name = "open_botline"`, `["--panel"] = { "keep", values = 1 }`, `["--target"] = { "keep", values = 1 }`, `rex.set("resume.trust.botline"`} {
		if !strings.Contains(action, want) {
			t.Errorf("botline.lua lacks %q", want)
		}
	}
	want := "-- botline: begin\nrequire(\"botline\")\nrex.bind(\"ctrl+a>b\", \"open_botline\")\n-- botline: end\n"
	if got := read(t, e.init); got != want {
		t.Fatalf("init.lua=%q", got)
	}
	if len(e.calls) != 1 || strings.Join(e.calls[0], " ") != "config check "+e.init {
		t.Fatalf("calls=%v", e.calls)
	}
	if !strings.Contains(e.out.String(), "rex config reload") {
		t.Fatalf("no reload hint:\n%s", e.out)
	}
}

func TestRexInstallTwiceLeavesOneBlock(t *testing.T) {
	e := newRexEnv(t)
	os.MkdirAll(e.dir, 0o755)
	os.WriteFile(e.init, []byte("rex.bind(\"cmd+d\", \"pane.split\")\n"), 0o640)
	if err := RexInstall(e.opts(false)); err != nil {
		t.Fatal(err)
	}
	first := read(t, e.init)
	if err := RexInstall(e.opts(false)); err != nil {
		t.Fatal(err)
	}
	if second := read(t, e.init); second != first {
		t.Fatalf("second run changed the file:\n%s\n---\n%s", first, second)
	}
	if n := strings.Count(first, blockBegin); n != 1 || strings.Count(first, `require("botline")`) != 1 {
		t.Fatalf("init.lua:\n%s", first)
	}
	if !strings.HasPrefix(first, "rex.bind(\"cmd+d\", \"pane.split\")\n\n"+blockBegin) {
		t.Fatalf("user content moved:\n%s", first)
	}
	if info, _ := os.Stat(e.init); info.Mode().Perm() != 0o640 {
		t.Fatalf("mode=%o", info.Mode().Perm())
	}
}

func TestRexInstallReplacesTheBlockWhenTheKeyChanges(t *testing.T) {
	e := newRexEnv(t)
	os.MkdirAll(e.dir, 0o755)
	os.WriteFile(e.init, []byte("-- top\n"+blockBegin+"\nrequire(\"botline\")\nrex.bind(\"ctrl+x\", \"open_botline\")\n"+blockEnd+"\n-- bottom\n"), 0o644)
	o := e.opts(false)
	o.Key = "ctrl+b>b"
	if err := RexInstall(o); err != nil {
		t.Fatal(err)
	}
	got := read(t, e.init)
	if strings.Contains(got, "ctrl+x") || !strings.Contains(got, `"ctrl+b>b"`) || !strings.HasPrefix(got, "-- top\n") || !strings.HasSuffix(got, "-- bottom\n") || strings.Count(got, blockBegin) != 1 {
		t.Fatalf("init.lua:\n%s", got)
	}
}

func TestRexInstallRespectsAnExistingRequireAndBinding(t *testing.T) {
	cases := map[string]struct{ in, wantBlock string }{
		"require only": {"require(\"botline\")\n", "rex.bind(\"ctrl+a>b\", \"open_botline\")"},
		"single quote": {"require 'botline'\n", "rex.bind("},
		"bind only":    {"rex.bind('alt+b', 'open_botline')\n", "require(\"botline\")"},
	}
	for name, c := range cases {
		e := newRexEnv(t)
		os.MkdirAll(e.dir, 0o755)
		os.WriteFile(e.init, []byte(c.in), 0o644)
		if err := RexInstall(e.opts(false)); err != nil {
			t.Fatal(name, err)
		}
		got := read(t, e.init)
		if !strings.Contains(got, c.wantBlock) || strings.Count(got, "require") != 1 && name != "bind only" || strings.Count(got, "open_botline") != 1 && name != "require only" {
			t.Errorf("%s:\n%s", name, got)
		}
		if strings.Count(got, `require`) > 1 || strings.Count(got, `open_botline`) > 1 {
			t.Errorf("%s added a duplicate:\n%s", name, got)
		}
	}
	e := newRexEnv(t)
	os.MkdirAll(e.dir, 0o755)
	both := "require(\"botline\")\nrex.bind(\"alt+b\", \"open_botline\")\n"
	os.WriteFile(e.init, []byte(both), 0o644)
	if err := RexInstall(e.opts(false)); err != nil {
		t.Fatal(err)
	}
	if got := read(t, e.init); got != both {
		t.Fatalf("a complete init.lua was changed:\n%s", got)
	}
}

func TestACommentedRequireDoesNotCount(t *testing.T) {
	got, changed, err := UpdateInit("-- require(\"botline\")\n", DefaultKey)
	if err != nil || !changed || strings.Count(got, `require("botline")`) != 2 {
		t.Fatalf("got=%q changed=%v err=%v", got, changed, err)
	}
}

func TestUnbalancedMarkersAreRefused(t *testing.T) {
	if _, _, err := UpdateInit(blockBegin+"\nrequire(\"botline\")\n", DefaultKey); err == nil {
		t.Fatal("a begin marker without an end must not be guessed at")
	}
}

func TestRexInstallPrintWritesNothing(t *testing.T) {
	e := newRexEnv(t)
	if err := RexInstall(e.opts(true)); err != nil {
		t.Fatal(err)
	}
	if exists(e.dir) {
		t.Fatalf("--print created %s", e.dir)
	}
	if len(e.calls) != 0 {
		t.Fatalf("--print ran rex: %v", e.calls)
	}
	for _, want := range []string{"botline.lua", `local botline = "/opt/homebrew/bin/botline"`, blockBegin, `rex.bind("ctrl+a>b", "open_botline")`} {
		if !strings.Contains(e.out.String(), want) {
			t.Errorf("--print output lacks %q:\n%s", want, e.out)
		}
	}

	os.MkdirAll(e.dir, 0o755)
	os.WriteFile(e.init, []byte("-- mine\n"), 0o644)
	if err := RexInstall(e.opts(true)); err != nil {
		t.Fatal(err)
	}
	if read(t, e.init) != "-- mine\n" || exists(filepath.Join(e.dir, "botline.lua")) {
		t.Fatal("--print changed files")
	}
}

func TestRexInstallWritesThroughASymlinkedInitFile(t *testing.T) {
	e := newRexEnv(t)
	real := filepath.Join(t.TempDir(), "dotfiles", "init.lua")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte("-- mine\n"), 0o644)
	os.MkdirAll(e.dir, 0o755)
	if err := os.Symlink(real, e.init); err != nil {
		t.Fatal(err)
	}
	if err := RexInstall(e.opts(false)); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(e.init); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced")
	}
	if got := read(t, real); !strings.Contains(got, blockBegin) || !strings.HasPrefix(got, "-- mine\n") {
		t.Fatalf("target:\n%s", got)
	}
}

func TestRexInstallRefusesADanglingSymlink(t *testing.T) {
	e := newRexEnv(t)
	outside := filepath.Join(t.TempDir(), "nowhere", "init.lua")
	os.MkdirAll(e.dir, 0o755)
	os.Symlink(outside, e.init)
	if err := RexInstall(e.opts(false)); err == nil {
		t.Fatal("a dangling link must be refused")
	}
	if exists(filepath.Dir(outside)) {
		t.Fatal("wrote outside the config")
	}
}

func TestRexInstallReportsAFailedCheck(t *testing.T) {
	e := newRexEnv(t)
	e.checkErr = errors.New("exit status 1")
	if err := RexInstall(e.opts(false)); err == nil {
		t.Fatal("a failed rex config check must fail the command")
	}
}

func TestRexInstallWithoutRexSaysSo(t *testing.T) {
	e := newRexEnv(t)
	o := e.opts(false)
	o.Rex = Rex{}
	if err := RexInstall(o); err != nil || !strings.Contains(e.out.String(), "rex is not on PATH") {
		t.Fatalf("err=%v out=%s", err, e.out)
	}
}

func TestLuaStringEscapes(t *testing.T) {
	if got := luaString("a\"b\\c\nd"); got != `"a\"b\\c\nd"` {
		t.Fatalf("got %s", got)
	}
	if got := luaUnquote(`a\"b\\c`); got != `a"b\c` {
		t.Fatalf("got %s", got)
	}
}

func TestRexPathsFollowRexConfigThenXDG(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	dir, init, _ := RexPaths(env(map[string]string{"REX_CONFIG": "/x/y/main.lua", "XDG_CONFIG_HOME": "/z"}))
	if dir != "/x/y" || init != "/x/y/main.lua" {
		t.Fatalf("%s %s", dir, init)
	}
	dir, init, _ = RexPaths(env(map[string]string{"XDG_CONFIG_HOME": "/z"}))
	if dir != "/z/rex" || init != "/z/rex/init.lua" {
		t.Fatalf("%s %s", dir, init)
	}
}
