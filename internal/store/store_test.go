package store

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/alexeira/botline/internal/eventlog"
)

var t0 = time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAppendAndReadByPanelInOrder(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "events.db"))
	s.Append("a", eventlog.Event{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "hello", At: t0})
	s.Append("b", eventlog.Event{Kind: eventlog.Sent, ID: "m2", At: t0})
	s.Append("a", eventlog.Event{Kind: eventlog.Accepted, ID: "m1", At: t0.Add(time.Second)})
	evs, last, err := s.Since("a", 0)
	if err != nil || len(evs) != 2 || evs[0].Text != "hello" || evs[1].Kind != eventlog.Accepted || !evs[1].At.Equal(t0.Add(time.Second)) {
		t.Fatalf("evs=%+v err=%v", evs, err)
	}
	more, last2, _ := s.Since("a", last)
	if len(more) != 0 || last2 != last {
		t.Fatalf("since the last seq there is nothing new: %+v", more)
	}
}

func TestFileIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "events.db")
	open(t, path)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%v err=%v", info.Mode().Perm(), err)
	}
}

func TestTwoWritersAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	a, b := open(t, path), open(t, path)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); a.Append("p", eventlog.Event{Kind: eventlog.StepUpdate, ID: "m1", At: t0}) }()
		go func() { defer wg.Done(); b.Append("p", eventlog.Event{Kind: eventlog.StepUpdate, ID: "m1", At: t0}) }()
	}
	wg.Wait()
	evs, _, err := a.Since("p", 0)
	if err != nil || len(evs) != 100 {
		t.Fatalf("got %d events, err=%v", len(evs), err)
	}
}

func TestPanelOfMessage(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "events.db"))
	s.Append("p-1", eventlog.Event{Kind: eventlog.Sent, ID: "m1", At: t0})
	if p, err := s.PanelOf("m1"); err != nil || p != "p-1" {
		t.Fatalf("panel=%q err=%v", p, err)
	}
	if _, err := s.PanelOf("nobody"); err == nil {
		t.Fatal("an unknown message id must fail")
	}
}
