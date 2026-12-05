package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexeira/botline/internal/config"
)

const plantedToken = "tok-0123456789abcdef0123456789abcdef-planted"

type docEnv struct {
	o   DoctorOptions
	out *bytes.Buffer
}

func newDoc(t *testing.T) *docEnv {
	t.Helper()
	root := t.TempDir()
	out := &bytes.Buffer{}
	rexDir := filepath.Join(root, "rex")
	return &docEnv{out: out, o: DoctorOptions{
		BotsPath: filepath.Join(root, "botline", "bots.json"), ServerPath: filepath.Join(root, "botline", "server.json"),
		Dir: rexDir, InitPath: filepath.Join(rexDir, "init.lua"),
		Rex: Rex{Path: "/usr/bin/rex", Run: func(...string) ([]byte, error) { return []byte("rex 1.0.1\ncommit: abc\n"), nil }},
		Getenv: func(k string) string {
			if k == "REX_BLOCK" {
				return "b-1"
			}
			return ""
		},
		Backend: func() (string, error) { return "osascript", nil },
		Probe:   func(config.Server) (bool, bool) { return false, false },
		Out:     out,
	}}
}

func (d *docEnv) write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	os.Chmod(path, mode)
}

func (d *docEnv) install(t *testing.T) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "botline")
	d.write(t, bin, "x", 0o755)
	d.write(t, filepath.Join(d.o.Dir, "botline.lua"), ActionLua(bin), 0o644)
	d.write(t, d.o.InitPath, "-- botline: begin\npcall(require, \"botline\")\nrex.bind(\"ctrl+a>b\", \"open_botline\")\n-- botline: end\n", 0o644)
}

func TestDoctorFailsOnAMissingBotsJSON(t *testing.T) {
	d := newDoc(t)
	if Doctor(d.o) {
		t.Fatal("doctor passed without bots.json")
	}
	if !strings.Contains(d.out.String(), "✗ bots.json not found") || !strings.Contains(d.out.String(), "fix: run: botline init") {
		t.Fatalf("out:\n%s", d.out)
	}
}

func TestDoctorPassesOnAHealthySetupAndPrintsNoSecret(t *testing.T) {
	d := newDoc(t)
	d.install(t)
	d.write(t, d.o.BotsPath, `[{"id":"grok","webhook_url":"https://hooks.example.com/x","key":"`+secretKey+`"}]`, 0o600)
	d.write(t, d.o.ServerPath, `{"listen":"100.64.0.7:7298","token":"`+plantedToken+`"}`, 0o600)
	d.o.Probe = func(config.Server) (bool, bool) { return true, true }
	if !Doctor(d.o) {
		t.Fatalf("doctor failed:\n%s", d.out)
	}
	out := d.out.String()
	for _, want := range []string{"✓ rex on PATH: rex 1.0.1", "✓ running inside Rex", "✓ bots.json loads: bots 1, with a webhook 1", "✓ reply server answers on http://100.64.0.7:7298", "✓ Rex action file points to", "✓ init.lua loads botline", "✓ clipboard backend: osascript"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, secretKey) || strings.Contains(out, plantedToken) {
		t.Fatalf("doctor printed a secret:\n%s", out)
	}
}

func TestDoctorNeverEchoesSecretsFromBrokenFiles(t *testing.T) {
	bad := map[string]string{
		"syntax":  `[{"id":"a","key":` + secretKey + `}]`,
		"type":    `[{"id":"a","webhook_url":"https://x.example","key":123}]`,
		"no hook": `[{"id":"a","key":"` + secretKey + `"}]`,
		"http":    `[{"id":"a","webhook_url":"http://evil.example/` + secretKey + `","key":"k"}]`,
	}
	for name, content := range bad {
		d := newDoc(t)
		d.write(t, d.o.BotsPath, content, 0o600)
		d.write(t, d.o.ServerPath, `{"listen":"0.0.0.0:7298","token":"`+plantedToken+`"}`, 0o600)
		if Doctor(d.o) {
			t.Errorf("%s: doctor passed", name)
		}
		if out := d.out.String(); strings.Contains(out, secretKey) || strings.Contains(out, plantedToken) {
			t.Errorf("%s: printed a secret:\n%s", name, out)
		}
	}
}

func TestDoctorChecksModes(t *testing.T) {
	d := newDoc(t)
	d.write(t, d.o.BotsPath, `[{"id":"grok","webhook_url":"https://hooks.example.com/x","key":"k"}]`, 0o644)
	d.write(t, d.o.ServerPath, `{"listen":"100.64.0.7:7298","token":"`+plantedToken+`"}`, 0o640)
	if Doctor(d.o) {
		t.Fatal("open modes passed")
	}
	if out := d.out.String(); !strings.Contains(out, "bots.json has mode 644") || !strings.Contains(out, "chmod 600") || !strings.Contains(out, "server.json has mode 640") {
		t.Fatalf("out:\n%s", out)
	}
}

func TestDoctorServerAddress(t *testing.T) {
	d := newDoc(t)
	d.write(t, d.o.ServerPath, `{"listen":"203.0.113.9:7298","token":"`+plantedToken+`"}`, 0o600)
	if checks := d.o.checkServer(); checks[len(checks)-1].Status != Fail || !strings.Contains(checks[len(checks)-1].Msg, "not a private address") {
		t.Errorf("public address: %+v", checks)
	}
	cases := map[string]Status{"127.0.0.1:7298": Warn, "192.168.1.5:7298": OK}
	for listen, want := range cases {
		d := newDoc(t)
		d.write(t, d.o.ServerPath, `{"listen":"`+listen+`","token":"`+plantedToken+`"}`, 0o600)
		checks := d.o.checkServer()
		found := false
		for _, c := range checks {
			if strings.Contains(c.Msg, "reply server address") {
				found = true
				if c.Status != want {
					t.Errorf("%s: %s %s", listen, c.Status, c.Msg)
				}
			}
		}
		if !found {
			t.Errorf("%s: no address check: %+v", listen, checks)
		}
	}
}

func TestDoctorWarnsWhenAnotherProgramHoldsThePort(t *testing.T) {
	d := newDoc(t)
	d.write(t, d.o.ServerPath, `{"listen":"192.168.1.5:7298","token":"`+plantedToken+`"}`, 0o600)
	d.o.Probe = func(config.Server) (bool, bool) { return true, false }
	var warned bool
	for _, c := range d.o.checkServer() {
		warned = warned || c.Status == Warn && strings.Contains(c.Msg, "something else")
	}
	if !warned {
		t.Fatal("no warning")
	}
}

func TestDoctorActionChecks(t *testing.T) {
	d := newDoc(t)
	checks := d.o.checkAction()
	if checks[0].Status != Fail || checks[1].Status != Fail {
		t.Fatalf("%+v", checks)
	}
	d.install(t)
	os.Remove(extractBin(t, d))
	checks = d.o.checkAction()
	if checks[0].Status != Fail || !strings.Contains(checks[0].Msg, "does not exist") {
		t.Fatalf("a missing binary passed: %+v", checks[0])
	}
	d.write(t, d.o.InitPath, "-- require(\"botline\")\n", 0o644)
	if checks = d.o.checkAction(); checks[1].Status != Fail {
		t.Fatalf("a commented require passed: %+v", checks[1])
	}
	d.write(t, d.o.InitPath, "require(\"botline\")\n", 0o644)
	if checks = d.o.checkAction(); checks[1].Status != Warn {
		t.Fatalf("a missing binding must warn: %+v", checks[1])
	}
}

func extractBin(t *testing.T, d *docEnv) string {
	t.Helper()
	m := binRe.FindSubmatch([]byte(read(t, filepath.Join(d.o.Dir, "botline.lua"))))
	if m == nil {
		t.Fatal("no binary in botline.lua")
	}
	return luaUnquote(string(m[1]))
}

func TestDoctorRexAndClipboardChecks(t *testing.T) {
	d := newDoc(t)
	d.o.Rex = Rex{}
	d.o.Getenv = func(string) string { return "" }
	d.o.Backend = func() (string, error) { return "", errors.New("install wl-clipboard or xclip") }
	checks := append(d.o.checkRex(), d.o.checkClipboard())
	want := []Status{Fail, Warn, Warn}
	for i, c := range checks {
		if c.Status != want[i] {
			t.Errorf("%d: %s %s", i, c.Status, c.Msg)
		}
	}
}

func TestDoctorFlagsAnotherBotlineFirstOnPath(t *testing.T) {
	mk := func(dir string) string {
		d := filepath.Join(t.TempDir(), dir)
		os.MkdirAll(d, 0o755)
		p := filepath.Join(d, "botline")
		os.WriteFile(p, []byte("x"), 0o755)
		return p
	}
	a, b := mk("a"), mk("b")
	link := filepath.Join(t.TempDir(), "botline")
	os.Symlink(b, link)
	other := filepath.Join(t.TempDir(), "other")
	os.WriteFile(other, []byte("y"), 0o755)
	dirs := func(ps ...string) string {
		var out []string
		for _, p := range ps {
			out = append(out, filepath.Dir(p))
		}
		return strings.Join(out, string(os.PathListSeparator))
	}
	tests := []struct {
		name string
		path string
		self string
		want Status
		msg  string
	}{
		{"self first", dirs(a, b), a, OK, "this binary"},
		{"self through a symlink", dirs(link), b, OK, "this binary"},
		{"another first", dirs(a, b), b, Warn, "another botline comes first on PATH: " + a},
		{"self not on PATH", dirs(a), other, Warn, "another botline comes first on PATH: " + a},
		{"nothing on PATH", "", other, Warn, "not on PATH"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newDoc(t)
			d.o.Self = func() (string, error) { return tc.self, nil }
			d.o.Getenv = func(k string) string {
				if k == "PATH" {
					return tc.path
				}
				return ""
			}
			c := d.o.checkPath()
			if c.Status != tc.want || !strings.Contains(c.Msg, tc.msg) {
				t.Fatalf("%+v", c)
			}
			if tc.want == Warn && c.Fix == "" {
				t.Fatal("a warning needs a fix hint")
			}
		})
	}
}

func TestDoctorActionBuiltAtRunTimeWarns(t *testing.T) {
	d := newDoc(t)
	d.install(t)
	file := filepath.Join(d.o.Dir, "botline.lua")
	tests := []struct {
		name, content string
		want          Status
		fix           string
	}{
		{"getenv path", "local botline = os.getenv(\"HOME\") .. \"/go/bin/botline\"\nrex.action{ name = \"open_botline\" }\n", Warn, "run: botline rex install"},
		{"no action", "local botline = os.getenv(\"HOME\") .. \"/go/bin/botline\"\n", Fail, ""},
		{"literal path that is missing", "local botline = \"/nonexistent/botline\"\nrex.action{ name = \"open_botline\" }\n", Fail, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d.write(t, file, tc.content, 0o644)
			c := d.o.checkAction()[0]
			if c.Status != tc.want {
				t.Fatalf("%+v", c)
			}
			if tc.fix != "" && !strings.Contains(c.Fix, tc.fix) {
				t.Fatalf("fix=%q", c.Fix)
			}
		})
	}
}
