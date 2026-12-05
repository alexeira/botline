package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const plantedKey = "sk-planted-cli-key-123456"

// isolate points every config lookup at a temp dir and hides rex, so no test
// can read or write the developer's real files or start the real rex.
func isolate(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("REX_CONFIG", "")
	t.Setenv("REX_BLOCK", "")
	t.Setenv("PATH", t.TempDir())
	return root
}

func TestInitThroughTheCommandLine(t *testing.T) {
	root := isolate(t)
	code, stdout, stderr := run(plantedKey+"\n", "init", "--id", "grok", "--url", "https://hooks.example.com/x", "--key-stdin")
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	path := filepath.Join(root, "config", "botline", "bots.json")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("info=%v err=%v", info, err)
	}
	if strings.Contains(stdout+stderr, plantedKey) {
		t.Fatal("init printed the key")
	}
	code, _, stderr = run(plantedKey+"\n", "init", "--id", "grok", "--url", "https://hooks.example.com/x", "--key-stdin")
	if code != 1 || !strings.Contains(stderr, "--force") {
		t.Fatalf("second init: code=%d stderr=%s", code, stderr)
	}
}

func TestDoctorExitsOneWithoutBotsJSONAndZeroWhenHealthy(t *testing.T) {
	root := isolate(t)
	code, stdout, _ := run("", "doctor")
	if code != 1 || !strings.Contains(stdout, "✗ bots.json not found") {
		t.Fatalf("code=%d stdout:\n%s", code, stdout)
	}

	if code, _, stderr := run(plantedKey+"\n", "init", "--id", "grok", "--url", "https://hooks.example.com/x", "--key-stdin"); code != 0 {
		t.Fatal(stderr)
	}
	// The planted key must not appear in any doctor output, whatever fails.
	_, stdout, stderr := run("", "doctor")
	if strings.Contains(stdout+stderr, plantedKey) {
		t.Fatalf("doctor printed the key:\n%s", stdout)
	}
	if !strings.Contains(stdout, "✓ bots.json loads") {
		t.Fatalf("stdout:\n%s", stdout)
	}
	_ = root
}

func TestRexInstallPrintChangesNothingAndInstallWritesTheFiles(t *testing.T) {
	root := isolate(t)
	rexDir := filepath.Join(root, "config", "rex")
	code, stdout, stderr := run("", "rex", "install", "--print")
	if code != 0 || !strings.Contains(stdout, "open_botline") {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	if _, err := os.Stat(rexDir); err == nil {
		t.Fatal("--print created the Rex config directory")
	}
	if code, _, stderr := run("", "rex", "install", "--key", "ctrl+b>b"); code != 0 {
		t.Fatal(stderr)
	}
	init, _ := os.ReadFile(filepath.Join(rexDir, "init.lua"))
	if !strings.Contains(string(init), `rex.bind("ctrl+b>b", "open_botline")`) {
		t.Fatalf("init.lua:\n%s", init)
	}
	if _, err := os.Stat(filepath.Join(rexDir, "botline.lua")); err != nil {
		t.Fatal(err)
	}
}

func TestRexWithoutASubcommandIsAnError(t *testing.T) {
	isolate(t)
	if code, _, stderr := run("", "rex"); code != 1 || !strings.Contains(stderr, "usage") {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
}
