package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInitServerWritesAPrivateFileWithARandomToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.json")
	if err := InitServer(path, "100.64.0.7:7298"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o", info.Mode().Perm())
	}
	s, err := LoadServer(path)
	if err != nil || s.Listen != "100.64.0.7:7298" || len(s.Token.Reveal()) < 32 {
		t.Fatalf("server=%+v err=%v", s, err)
	}
	if err := InitServer(path, "100.64.0.7:7298"); err == nil {
		t.Fatal("init must not overwrite an existing token")
	}
}

func TestLoadServerRejectsOpenPermissionsAndWildcardListen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.json")
	os.WriteFile(path, []byte(`{"listen":"100.1.2.3:7298","token":"0123456789abcdef0123456789abcdef"}`), 0o644)
	if _, err := LoadServer(path); !errors.Is(err, ErrOpenPermissions) {
		t.Fatalf("err=%v", err)
	}
	for _, listen := range []string{":7298", "0.0.0.0:7298", "[::]:7298"} {
		if err := InitServer(filepath.Join(t.TempDir(), "s.json"), listen); err == nil {
			t.Errorf("%s: listening on every address must be refused", listen)
		}
	}
}

func TestListenMustBeOnePrivateAddress(t *testing.T) {
	for _, ok := range []string{"100.64.0.7:7298", "100.127.255.1:1", "10.1.2.3:7298", "172.16.0.1:7298", "192.168.1.9:7298", "127.0.0.1:7298", "[fd12::1]:7298"} {
		if err := CheckListen(ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"8.8.8.8:7298", "100.128.0.1:7298", "172.32.0.1:7298", "[2001:db8::1]:7298", "example.com:7298", "7298", ":7298"} {
		if err := CheckListen(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	path := filepath.Join(t.TempDir(), "server.json")
	if err := InitServer(path, "8.8.8.8:7298"); err == nil {
		t.Fatal("serve --init accepted a public address")
	}
	os.WriteFile(path, []byte(`{"listen":"8.8.8.8:7298","token":"0123456789abcdef0123456789abcdef"}`), 0o600)
	if _, err := LoadServer(path); err == nil {
		t.Fatal("LoadServer accepted a public address")
	}
}
