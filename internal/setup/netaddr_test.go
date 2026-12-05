package setup

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestBinaryPathPrefersTheSymlinkTheShellFinds(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "Caskroom", "botline")
	link := filepath.Join(dir, "bin", "botline")
	other := filepath.Join(dir, "elsewhere", "botline")
	for _, p := range []string{real, other} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o755)
	}
	os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	exe := func() (string, error) { return real, nil }
	if got, _ := binaryPath(func(string) (string, error) { return link, nil }, exe); got != link {
		t.Fatalf("got %s, want the symlink %s", got, link)
	}
	if got, _ := binaryPath(func(string) (string, error) { return other, nil }, exe); got != real {
		t.Fatalf("a different file on PATH must not win: %s", got)
	}
	if got, _ := binaryPath(func(string) (string, error) { return "", os.ErrNotExist }, exe); got != real {
		t.Fatalf("got %s", got)
	}
}

func TestListenAddr(t *testing.T) {
	good := map[string]string{"100.64.0.7": "100.64.0.7:7298", "10.0.0.5:9000": "10.0.0.5:9000", "172.31.1.1": "172.31.1.1:7298", "192.168.0.2": "192.168.0.2:7298"}
	for in, want := range good {
		if got, err := listenAddr(in); err != nil || got != want {
			t.Errorf("%s: got %q err=%v", in, got, err)
		}
	}
	for _, in := range []string{"8.8.8.8", "172.32.0.1", "100.128.0.1", "169.254.1.1", "::1", "0.0.0.0", "host"} {
		if _, err := listenAddr(in); err == nil {
			t.Errorf("%s accepted", in)
		}
	}
}

func TestCandidatesOrderAndDedupe(t *testing.T) {
	mk := func(s string) net.Addr { ip, n, _ := net.ParseCIDR(s); return &net.IPNet{IP: ip, Mask: n.Mask} }
	got := candidates([]net.Addr{mk("192.168.1.2/24"), mk("100.100.1.1/10"), mk("192.168.1.2/24"), mk("10.0.0.1/8")})
	want := []string{"100.100.1.1", "192.168.1.2", "10.0.0.1"}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i].IP != want[i] {
			t.Fatalf("got %+v", got)
		}
	}
}
