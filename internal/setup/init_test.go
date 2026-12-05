package setup

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexeira/botline/internal/config"
)

const secretKey = "sk-planted-key-0123456789"

func newInit(t *testing.T, in string) (InitOptions, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	out := &bytes.Buffer{}
	return InitOptions{
		BotsPath:   filepath.Join(dir, "botline", "bots.json"),
		ServerPath: filepath.Join(dir, "botline", "server.json"),
		ID:         "grok", URL: "https://hooks.example.com/x", KeyStdin: true,
		In: strings.NewReader(in), Out: out,
		Addrs: func() ([]net.Addr, error) { return nil, nil },
	}, out
}

func TestInitWritesBotsJSONWithMode600AndNeverPrintsTheKey(t *testing.T) {
	o, out := newInit(t, secretKey+"\n")
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(o.BotsPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("info=%v err=%v", info, err)
	}
	bots, err := config.Load(o.BotsPath)
	if err != nil || len(bots) != 1 || bots[0].ID != "grok" || bots[0].Name != "grok" || bots[0].Key.Reveal() != secretKey {
		t.Fatalf("bots=%+v err=%v", bots, err)
	}
	if strings.Contains(out.String(), secretKey) {
		t.Fatalf("init printed the key:\n%s", out)
	}
}

func TestInitRefusesToOverwriteWithoutForce(t *testing.T) {
	o, _ := newInit(t, secretKey+"\n")
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(o.BotsPath)
	o.In = strings.NewReader("sk-other\n")
	err := Init(o)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("err=%v", err)
	}
	if after, _ := os.ReadFile(o.BotsPath); !bytes.Equal(before, after) {
		t.Fatal("a refused init changed the file")
	}
	o.In, o.Force = strings.NewReader("sk-other\n"), true
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	bots, _ := config.Load(o.BotsPath)
	if bots[0].Key.Reveal() != "sk-other" {
		t.Fatal("--force did not replace the file")
	}
	if info, _ := os.Stat(o.BotsPath); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o after force", info.Mode().Perm())
	}
}

func TestInitRejectsAnInsecureWebhookBeforeWriting(t *testing.T) {
	for _, url := range []string{"http://hooks.example.com/x", "https://", "ftp://x"} {
		o, _ := newInit(t, secretKey+"\n")
		o.URL = url
		if err := Init(o); err == nil {
			t.Errorf("%s was accepted", url)
		}
		if exists(o.BotsPath) {
			t.Errorf("%s: a file was written", url)
		}
	}
	o, _ := newInit(t, secretKey+"\n")
	o.URL = "http://127.0.0.1:8787"
	if err := Init(o); err != nil {
		t.Fatalf("loopback http must be accepted: %v", err)
	}
}

func TestInitWithoutATerminalNeedsTheValuesFromFlags(t *testing.T) {
	o, _ := newInit(t, "")
	o.URL = ""
	if err := Init(o); err == nil || !strings.Contains(err.Error(), "--url") {
		t.Fatalf("err=%v", err)
	}
	o, _ = newInit(t, "")
	o.KeyStdin = false
	if err := Init(o); err == nil || !strings.Contains(err.Error(), "key") {
		t.Fatalf("err=%v", err)
	}
}

func TestInteractiveInitAsksForEverythingAndRepromptsOnABadURL(t *testing.T) {
	o, out := newInit(t, "reviewer\nReviewer\nhttp://example.com\nhttps://example.com/h\n"+secretKey+"\nn\n")
	o.ID, o.URL, o.KeyStdin, o.Interactive = "", "", false, true
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	bots, err := config.Load(o.BotsPath)
	if err != nil || bots[0].ID != "reviewer" || bots[0].Name != "Reviewer" || bots[0].WebhookURL != "https://example.com/h" {
		t.Fatalf("bots=%+v err=%v", bots, err)
	}
	if !strings.Contains(out.String(), "https") || exists(o.ServerPath) {
		t.Fatalf("out=%s", out)
	}
}

func TestInteractiveInitReadsTheKeyWithoutEcho(t *testing.T) {
	o, _ := newInit(t, "")
	o.KeyStdin, o.Interactive = false, true
	o.ReadSecret = func(string) (string, error) { return secretKey, nil }
	o.In = strings.NewReader("\nn\n")
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	if bots, _ := config.Load(o.BotsPath); bots[0].Key.Reveal() != secretKey {
		t.Fatal("key from ReadSecret was not used")
	}
}

func fakeAddrs(cidrs ...string) func() ([]net.Addr, error) {
	return func() ([]net.Addr, error) {
		var out []net.Addr
		for _, c := range cidrs {
			ip, n, _ := net.ParseCIDR(c)
			out = append(out, &net.IPNet{IP: ip, Mask: n.Mask})
		}
		return out, nil
	}
}

func TestInitRemoteListsTailscaleFirstAndNeverAPublicOrWildcardAddress(t *testing.T) {
	o, out := newInit(t, "\ny\n1\n")
	o.KeyStdin, o.Interactive = false, true
	o.ReadSecret = func(string) (string, error) { return secretKey, nil }
	o.Addrs = fakeAddrs("203.0.113.9/24", "192.168.1.20/24", "127.0.0.1/8", "100.64.0.7/10", "0.0.0.0/0", "fe80::1/64", "10.1.2.3/8")
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if i, j := strings.Index(text, "1) 100.64.0.7"), strings.Index(text, "2) "); i < 0 || j < i {
		t.Fatalf("Tailscale is not first:\n%s", text)
	}
	for _, bad := range []string{"203.0.113.9", "127.0.0.1", "0.0.0.0", "fe80"} {
		if strings.Contains(text, bad) {
			t.Fatalf("offered %s:\n%s", bad, text)
		}
	}
	srv, err := config.LoadServer(o.ServerPath)
	if err != nil || srv.Listen != "100.64.0.7:7298" {
		t.Fatalf("srv=%+v err=%v", srv, err)
	}
	if info, _ := os.Stat(o.ServerPath); info.Mode().Perm() != 0o600 {
		t.Fatalf("server.json mode=%o", info.Mode().Perm())
	}
	if !strings.Contains(text, "http://100.64.0.7:7298") {
		t.Fatalf("no reply URL:\n%s", text)
	}
	if strings.Contains(text, srv.Token.String()) || strings.Contains(text, "Token:") {
		t.Fatalf("token shown without --show-token:\n%s", text)
	}
}

func readToken(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(data), `"token": "`)
	token, _, _ := strings.Cut(rest, `"`)
	return token
}

func TestInitShowTokenPrintsItOnce(t *testing.T) {
	o, out := newInit(t, secretKey+"\n")
	o.Listen, o.ShowToken = "192.168.1.20", true
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	token := readToken(t, o.ServerPath)
	if len(token) < 32 || !strings.Contains(out.String(), "Token: "+token) {
		t.Fatalf("token=%q out=%s", token, out)
	}
	o2, out2 := newInit(t, secretKey+"\n")
	o2.Listen = "192.168.1.20"
	if err := Init(o2); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out2.String(), readToken(t, o2.ServerPath)) {
		t.Fatal("token printed without --show-token")
	}
}

func TestInitRefusesAPublicListenAddressBeforeWritingAnything(t *testing.T) {
	for _, l := range []string{"203.0.113.9", "0.0.0.0:7298", "127.0.0.1", "example.com", ":7298"} {
		o, _ := newInit(t, secretKey+"\n")
		o.Listen = l
		if err := Init(o); err == nil {
			t.Errorf("%s accepted", l)
		}
		if exists(o.BotsPath) || exists(o.ServerPath) {
			t.Errorf("%s: files written", l)
		}
	}
}

func TestInitKeepsAnExistingServerJSON(t *testing.T) {
	o, out := newInit(t, secretKey+"\n")
	o.Listen = "192.168.1.20:7300"
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(o.ServerPath)
	o.Force, o.Listen, o.In = true, "192.168.1.21", strings.NewReader(secretKey+"\n")
	if err := Init(o); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(o.ServerPath); !bytes.Equal(before, after) {
		t.Fatal("init replaced the token")
	}
	if !strings.Contains(out.String(), "kept it") {
		t.Fatalf("out=%s", out)
	}
}

func TestInitRejectsABadColor(t *testing.T) {
	o, _ := newInit(t, secretKey+"\n")
	o.Color = "red"
	if err := Init(o); err == nil || !strings.Contains(err.Error(), "--color") {
		t.Fatalf("err=%v", err)
	}
}
