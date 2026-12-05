package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/server"
	"github.com/alexeira/botline/internal/store"
)

const retryServeEvery = 15 * time.Second

// serveReplies keeps the reply server up while ctx lives. When the address
// is missing (Tailscale down) or another panel holds it, it tries again, so
// the panel that is still open takes over when the other one quits. Each
// status change goes to the channel: "" means a botline listens.
func serveReplies(ctx context.Context, db *store.Store, cfg config.Server, every time.Duration) <-chan string {
	status := make(chan string, 1)
	go func() {
		last := "-"
		report := func(s string) {
			if s == last {
				return
			}
			last = s
			select {
			case <-status:
			default:
			}
			status <- s
		}
		for {
			report(serveOnce(ctx, db, cfg, report))
			select {
			case <-ctx.Done():
				return
			case <-time.After(every):
			}
		}
	}()
	return status
}

// serveOnce serves until ctx ends when it can bind; otherwise it says why not.
func serveOnce(ctx context.Context, db *store.Store, cfg config.Server, listening func(string)) string {
	srv, ln, err := server.Listen(db, cfg)
	switch {
	case errors.Is(err, syscall.EADDRINUSE):
		// While a panel hands the port over, the old server can already be
		// closing; only a port that keeps failing the ping is someone else's.
		for try := 0; try < 3; try++ {
			if server.Ping(cfg) {
				return ""
			}
			select {
			case <-ctx.Done():
				return ""
			case <-time.After(time.Second):
			}
			if srv, ln, err := server.Listen(db, cfg); err == nil {
				return serveOn(ctx, srv, ln, listening)
			}
		}
		return cfg.Listen + " is in use by another program"
	case err != nil:
		return "cannot listen on " + cfg.Listen
	}
	return serveOn(ctx, srv, ln, listening)
}

func serveOn(ctx context.Context, srv *http.Server, ln net.Listener, listening func(string)) string {
	go srv.Serve(ln)
	listening("")
	<-ctx.Done()
	srv.Close()
	return ""
}
