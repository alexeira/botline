package ui

import (
	"path/filepath"
	"testing"

	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/store"
)

func newJournal(t *testing.T) *store.Panel {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s.Panel("p")
}

func readAll(j *store.Panel) ([]eventlog.Event, error) {
	entries, _, err := j.Since(0)
	var evs []eventlog.Event
	for _, e := range entries {
		evs = append(evs, e.Event)
	}
	return evs, err
}

func TestPullAppliesOtherWritersOnceAndSkipsOwnEvents(t *testing.T) {
	j := newJournal(t)
	m := New(Options{Log: j})
	m.record(eventlog.Event{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "hello"})
	if _, err := j.Append(eventlog.Event{Kind: eventlog.Replied, ID: "m1", Bot: "reviewer", Text: "from the CLI"}); err != nil {
		t.Fatal(err)
	}
	m.Update(pollMsg{})
	m.Update(pollMsg{})
	if len(m.state.Messages) != 1 {
		t.Fatalf("own send applied twice: %d messages", len(m.state.Messages))
	}
	if r := m.state.Messages[0].Replies; len(r) != 1 || r[0].Text != "from the CLI" {
		t.Fatalf("replies=%+v", r)
	}
}
