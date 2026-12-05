package setup

import (
	"fmt"
	"net"
	"sort"

	"github.com/alexeira/botline/internal/config"
)

type addrClass int

const (
	classOther addrClass = iota // public, loopback, link-local, IPv6
	classPrivate
	classTailscale
)

func classify(ip net.IP) addrClass {
	switch {
	case config.IsTailscale(ip):
		return classTailscale
	case config.IsPrivate(ip):
		return classPrivate
	}
	return classOther
}

type candidate struct {
	IP    string
	Label string
}

// candidates lists the addresses the reply server may listen on: Tailscale
// first, then private ones. A public address or a wildcard is never offered,
// because the token is the only check on a request.
func candidates(addrs []net.Addr) []candidate {
	type found struct {
		ip    string
		class addrClass
	}
	var all []found
	seen := map[string]bool{}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		c := classify(n.IP)
		if c == classOther || seen[n.IP.String()] {
			continue
		}
		seen[n.IP.String()] = true
		all = append(all, found{n.IP.String(), c})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].class > all[j].class })
	out := make([]candidate, len(all))
	for i, f := range all {
		label := "private network"
		if f.class == classTailscale {
			label = "Tailscale"
		}
		out[i] = candidate{IP: f.ip, Label: label}
	}
	return out
}

// listenAddr turns "IP" or "IP:port" into a listen address on the default
// port, and refuses anything config.CheckListen refuses.
func listenAddr(in string) (string, error) {
	host, port := in, DefaultPort
	if h, p, err := net.SplitHostPort(in); err == nil {
		host, port = h, p
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "", fmt.Errorf("%q is not an IP address", host)
	}
	if classify(ip) == classOther {
		return "", fmt.Errorf("%s is not a Tailscale (100.64.0.0/10) or private address", host)
	}
	listen := net.JoinHostPort(host, port)
	if err := config.CheckListen(listen); err != nil {
		return "", err
	}
	return listen, nil
}

// DefaultPort is the reply server's port when the user gives none.
const DefaultPort = "7298"
