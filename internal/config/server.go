package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
)

type Server struct {
	Listen string `json:"listen"`
	Token  Secret `json:"token"`
}

func DefaultServerPath() (string, error) {
	dir, err := configHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "botline", "server.json"), nil
}

var (
	tailscaleNet = mustCIDR("100.64.0.0/10")
	privateNets  = []*net.IPNet{mustCIDR("10.0.0.0/8"), mustCIDR("172.16.0.0/12"), mustCIDR("192.168.0.0/16"), mustCIDR("fc00::/7")}
)

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// IsTailscale reports whether ip is in the Tailscale range 100.64.0.0/10.
func IsTailscale(ip net.IP) bool { return tailscaleNet.Contains(ip) }

// IsPrivate reports whether ip is in RFC 1918 or the IPv6 unique-local range.
func IsPrivate(ip net.IP) bool {
	for _, n := range privateNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// CheckListen accepts only one loopback, Tailscale or private address. The
// token is the only check on a request, so a wildcard, a host name or a
// public address is refused.
func CheckListen(listen string) error {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return fmt.Errorf("listen %q: %w", listen, err)
	}
	ip := net.ParseIP(host)
	switch {
	case ip == nil:
		return fmt.Errorf("listen %q: give one IP address, such as this machine's Tailscale IP", listen)
	case ip.IsUnspecified():
		return fmt.Errorf("listen %q: give one address, such as this machine's Tailscale IP, not every address", listen)
	case ip.IsLoopback() || IsTailscale(ip) || IsPrivate(ip):
		return nil
	}
	return fmt.Errorf("listen %q: not a private address; use a Tailscale (100.64.0.0/10), private (10/8, 172.16/12, 192.168/16, fc00::/7) or loopback IP", listen)
}

func InitServer(path, listen string) error {
	_, err := InitServerToken(path, listen)
	return err
}

// InitServerToken is InitServer for a caller that has to show the new token
// once; the token is never read back from the file.
func InitServerToken(path, listen string) (string, error) {
	if err := CheckListen(listen); err != nil {
		return "", err
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b[:])
	data, err := json.MarshalIndent(map[string]string{"listen": listen, "token": token}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return token, writeNew(path, append(data, '\n'))
}

// writeNew writes data to a temp file in the same directory, then links it
// into place. The link fails when path exists, so it never overwrites.
func writeNew(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".server-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), path); errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists; delete it to make a new token", path)
	} else if err != nil {
		return err
	}
	return nil
}

func LoadServer(path string) (Server, error) {
	data, err := readPrivate(path)
	if err != nil {
		return Server{}, err
	}
	var raw struct {
		Listen string `json:"listen"`
		Token  string `json:"token"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Server{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := CheckListen(raw.Listen); err != nil {
		return Server{}, fmt.Errorf("%s: %w", path, err)
	}
	if len(raw.Token) < 32 {
		return Server{}, fmt.Errorf("%s: token is missing or too short", path)
	}
	return Server{Listen: raw.Listen, Token: Secret(raw.Token)}, nil
}
