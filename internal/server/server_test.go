package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/store"
)

const token = "tok-123"

func setup(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	s.Append("p-1", eventlog.Event{Kind: eventlog.Sent, ID: "m1", Bot: "grok", At: time.Now()})
	srv := httptest.NewServer(Handler(s, token))
	t.Cleanup(srv.Close)
	return srv, s
}

func post(t *testing.T, srv *httptest.Server, path, auth, body string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func count(s *store.Store) int {
	evs, _, _ := s.Since("p-1", 0)
	return len(evs)
}

func TestReplyAndStepWriteToTheMessagesPanel(t *testing.T) {
	srv, s := setup(t)
	if c := post(t, srv, "/v1/reply", token, `{"id":"m1","bot":"grok","text":"hello"}`); c != http.StatusOK {
		t.Fatalf("reply status=%d", c)
	}
	if c := post(t, srv, "/v1/step", token, `{"id":"m1","bot":"reviewer","step":"p1","title":"searching","status":"running"}`); c != http.StatusOK {
		t.Fatalf("step status=%d", c)
	}
	evs, _, _ := s.Since("p-1", 0)
	if len(evs) != 3 || evs[1].Kind != eventlog.Replied || evs[1].Text != "hello" || evs[2].Kind != eventlog.StepUpdate || evs[2].Status != string(eventlog.Running) {
		t.Fatalf("evs=%+v", evs)
	}
}

func TestRejectsWithoutWriting(t *testing.T) {
	srv, s := setup(t)
	cases := []struct {
		name, path, auth, body string
		want                   int
	}{
		{"no token", "/v1/reply", "", `{"id":"m1","bot":"grok","text":"x"}`, http.StatusUnauthorized},
		{"wrong token", "/v1/reply", "nope", `{"id":"m1","bot":"grok","text":"x"}`, http.StatusUnauthorized},
		{"unknown id", "/v1/reply", token, `{"id":"m9","bot":"grok","text":"x"}`, http.StatusNotFound},
		{"empty text", "/v1/reply", token, `{"id":"m1","bot":"grok","text":"  "}`, http.StatusBadRequest},
		{"bad status", "/v1/step", token, `{"id":"m1","bot":"reviewer","step":"p1","status":"dancing"}`, http.StatusBadRequest},
		{"unknown field", "/v1/reply", token, `{"id":"m1","bot":"grok","text":"x","cmd":"rm"}`, http.StatusBadRequest},
		{"other path", "/v1/send", token, `{}`, http.StatusNotFound},
	}
	for _, c := range cases {
		if got := post(t, srv, c.path, c.auth, c.body); got != c.want {
			t.Errorf("%s: status=%d want %d", c.name, got, c.want)
		}
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/reply", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if resp, _ := srv.Client().Do(req); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET status=%d", resp.StatusCode)
	}
	if n := count(s); n != 1 {
		t.Fatalf("rejected requests wrote %d events", n-1)
	}
}

func TestBodyLimit(t *testing.T) {
	srv, s := setup(t)
	big := `{"id":"m1","bot":"grok","text":"` + strings.Repeat("a", 2<<20) + `"}`
	if c := post(t, srv, "/v1/reply", token, big); c != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d", c)
	}
	if count(s) != 1 {
		t.Fatal("an oversized body must write nothing")
	}
}

func TestRetriedReplyIsShownOnceAndEscapesAreDropped(t *testing.T) {
	srv, s := setup(t)
	body := `{"id":"m1","bot":"grok","text":"hello \u001b]8;;http://x\u0007link\u001b]8;;\u0007","reply_id":"r1"}`
	for i := 0; i < 2; i++ {
		if c := post(t, srv, "/v1/reply", token, body); c != http.StatusOK {
			t.Fatalf("try %d status=%d", i, c)
		}
	}
	evs, _, _ := s.Since("p-1", 0)
	st := eventlog.Replay(func() []eventlog.Event {
		var out []eventlog.Event
		for _, e := range evs {
			out = append(out, e.Event)
		}
		return out
	}())
	m := st.Messages[0]
	if len(m.Replies) != 1 || m.Replies[0].Text != "hello link" {
		t.Fatalf("answers=%+v", m.Replies)
	}
}

func TestPingTrailingDataAndEmptyToken(t *testing.T) {
	srv, _ := setup(t)
	if c := post(t, srv, "/v1/ping", token, ``); c != http.StatusOK {
		t.Fatalf("ping status=%d", c)
	}
	if c := post(t, srv, "/v1/ping", "", ``); c != http.StatusUnauthorized {
		t.Fatalf("ping without token status=%d", c)
	}
	if c := post(t, srv, "/v1/reply", token, `{"id":"m1","bot":"grok","text":"a"}{"x":1}`); c != http.StatusBadRequest {
		t.Fatalf("trailing data status=%d", c)
	}
	s, _ := store.Open(filepath.Join(t.TempDir(), "b.db"))
	defer s.Close()
	open := httptest.NewServer(Handler(s, ""))
	defer open.Close()
	if c := post(t, open, "/v1/reply", "", `{}`); c != http.StatusServiceUnavailable {
		t.Fatalf("a server without a token must refuse everything, status=%d", c)
	}
}
