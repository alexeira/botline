package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `[{"id":"g1","name":"Grok one","color":"#ff5f87","webhook_url":"http://127.0.0.1:1/hook","key":"sk-secret"}]`

func writeBots(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bots.json")
	if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadRejectsOpenPermissions(t *testing.T) {
	for _, mode := range []os.FileMode{0o644, 0o640, 0o604, 0o660, 0o777} {
		_, err := Load(writeBots(t, mode))
		if !errors.Is(err, ErrOpenPermissions) {
			t.Errorf("mode %o: got %v, want ErrOpenPermissions", mode, err)
		}
	}
}

func TestLoadAcceptsMode600(t *testing.T) {
	bots, err := Load(writeBots(t, 0o600))
	if err != nil {
		t.Fatal(err)
	}
	if len(bots) != 1 || bots[0].ID != "g1" || bots[0].Name != "Grok one" || bots[0].WebhookURL != "http://127.0.0.1:1/hook" {
		t.Fatalf("unexpected bots: %+v", bots)
	}
	if bots[0].Key.Reveal() != "sk-secret" {
		t.Fatalf("key not loaded")
	}
}

func TestKeyNeverPrints(t *testing.T) {
	bots, err := Load(writeBots(t, 0o600))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		fmt.Sprint(bots[0]), fmt.Sprintf("%+v", bots[0]), fmt.Sprintf("%#v", bots[0]),
		fmt.Sprintf("%v", bots[0].Key), fmt.Sprintf("%s", bots[0].Key), fmt.Sprintf("%q", bots[0].Key),
	} {
		if strings.Contains(s, "sk-secret") {
			t.Errorf("key leaked in %q", s)
		}
	}
}

func TestLoadRejectsInvalidBots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bots.json")
	if err := os.WriteFile(path, []byte(`[{"id":"g1","name":"no url","key":"k"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("want error for bot without url_webhook")
	}
}

func TestLoadViaInheritsWebhookAndKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bots.json")
	body := `[
	 {"id":"grok","name":"Grok","webhook_url":"https://hook","key":"sk-m"},
	 {"id":"tester","name":"Tester · X","via":"grok"}
	]`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	bots, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m := bots[1]
	if m.Via != "grok" || m.WebhookURL != "https://hook" || m.Key.Reveal() != "sk-m" {
		t.Fatalf("tester=%+v", m)
	}
	if bots[0].Color == "" || m.Color == "" || bots[0].Color == m.Color {
		t.Fatalf("bots without color get distinct generated colors: %q %q", bots[0].Color, m.Color)
	}
}

func TestLoadRejectsUnknownVia(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bots.json")
	if err := os.WriteFile(path, []byte(`[{"id":"tester","name":"M","via":"nobody"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("via must name a bot with a webhook")
	}
}

func TestGeneratedColorIsStable(t *testing.T) {
	if ColorFor("00bb1d4d") != ColorFor("00bb1d4d") {
		t.Fatal("same id, same color")
	}
}

func TestLoadRequiresHTTPSOutsideLoopback(t *testing.T) {
	cases := map[string]bool{
		"https://api.example.com/hook": true,
		"http://127.0.0.1:8787/hook":   true,
		"http://localhost:8787/hook":   true,
		"http://api.example.com/hook":  false,
		"http://100.64.0.7/hook":       false,
	}
	for hook, ok := range cases {
		path := filepath.Join(t.TempDir(), "bots.json")
		os.WriteFile(path, []byte(fmt.Sprintf(`[{"id":"g1","webhook_url":%q,"key":"k"}]`, hook)), 0o600)
		if _, err := Load(path); (err == nil) != ok {
			t.Errorf("%s: err=%v, want accepted=%v", hook, err, ok)
		}
	}
}
