package main

import (
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/alexeira/botline/internal/setup"
)

func TestResolveVersion(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Main: debug.Module{Version: v}}, true }
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	cases := []struct {
		injected string
		info     func() (*debug.BuildInfo, bool)
		want     string
	}{
		{"1.2.3", info("v9.9.9"), "1.2.3"},
		{"dev", info("v0.1.0"), "v0.1.0"},
		{"dev", info("(devel)"), "dev"},
		{"dev", info(""), "dev"},
		{"dev", none, "dev"},
	}
	for _, c := range cases {
		if got := resolveVersion(c.injected, c.info); got != c.want {
			t.Errorf("resolveVersion(%q) = %q, want %q", c.injected, got, c.want)
		}
	}
}

func TestVersionFlagPrintsTheInjectedValue(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "botline")
	build := exec.Command("go", "build", "-ldflags", "-X main.version=7.8.9", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, arg := range []string{"--version", "version"} {
		out, err := exec.Command(bin, arg).Output()
		if err != nil || strings.TrimSpace(string(out)) != "botline 7.8.9" {
			t.Errorf("%s: out=%q err=%v", arg, out, err)
		}
	}
}

func TestResumeArgsUseOnlyFlagsTheTrustRuleListsAndStayAbsolute(t *testing.T) {
	args := resumeArgs("/opt/bin/botline", "p-1", "/c/bots.json", "/s", "b-9")
	for _, a := range args[1:] {
		if strings.HasPrefix(a, "--") && !slices.Contains(setup.ResumeFlags, a) {
			t.Errorf("%s is not in setup.ResumeFlags: the trust rule would refuse the resume", a)
		}
	}
	for _, f := range setup.ResumeFlags {
		if !slices.Contains(args, f) {
			t.Errorf("setup.ResumeFlags lists %s, which resumeArgs never passes", f)
		}
	}
	if without := resumeArgs("/b", "p", "/c", "/s", ""); slices.Contains(without, "--target") {
		t.Error("--target passed without a target")
	}
}
