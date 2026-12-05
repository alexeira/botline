package main

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/server"
	"github.com/alexeira/botline/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func serverCfg(listen string) config.Server {
	return config.Server{Listen: listen, Token: config.Secret("0123456789abcdef0123456789abcdef")}
}

func freeAddr(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func next(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case s := <-ch:
		return s
	case <-time.After(6 * time.Second):
		t.Fatal("no status")
		return ""
	}
}

// 192.0.2.1 is TEST-NET-1: never local, like a Tailscale IP while Tailscale is down.
func TestMissingAddressIsReportedNotFatal(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if s := next(t, serveReplies(ctx, testStore(t), serverCfg("192.0.2.1:7298"), time.Hour)); !strings.Contains(s, "192.0.2.1") {
		t.Fatalf("status=%q", s)
	}
}

func TestForeignListenerIsReported(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if s := next(t, serveReplies(ctx, testStore(t), serverCfg(ln.Addr().String()), time.Hour)); !strings.Contains(s, "another program") {
		t.Fatalf("status=%q", s)
	}
}

func TestSecondPanelTakesOverWhenTheFirstQuits(t *testing.T) {
	addr := freeAddr(t)
	db := testStore(t)
	ctxA, quitA := context.WithCancel(context.Background())
	if s := next(t, serveReplies(ctxA, db, serverCfg(addr), time.Hour)); s != "" {
		t.Fatalf("A status=%q", s)
	}
	ctxB, quitB := context.WithCancel(context.Background())
	defer quitB()
	statusB := serveReplies(ctxB, db, serverCfg(addr), 50*time.Millisecond)
	if s := next(t, statusB); s != "" {
		t.Fatalf("B must see botline on the port, status=%q", s)
	}
	quitA()
	time.Sleep(100 * time.Millisecond)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if server.Ping(serverCfg(addr)) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("nobody serves after A quit")
}
