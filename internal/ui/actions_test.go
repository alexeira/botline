package ui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/eventlog"
)

func TestXNeedsASecondPress(t *testing.T) {
	m, j := twoMsgs(t)
	m.focus.Set(paneTimeline)
	m.selected = 0
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if len(m.visible()) != 2 {
		t.Fatal("one x discarded the message")
	}
	m.Update(disarmMsg{id: "m1"})
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if len(m.visible()) != 2 {
		t.Fatal("an x after the confirm window discarded the message")
	}
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if vis := m.visible(); len(vis) != 1 || vis[0].ID != "m2" {
		t.Fatalf("x x must discard m1, visible=%d", len(vis))
	}
	if got := kinds(t, j); got[len(got)-1] != eventlog.Discarded {
		t.Fatalf("events=%v", got)
	}
}

func TestRRetriesAFailedSendWithTheSameID(t *testing.T) {
	var posts atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1) }))
	defer hook.Close()
	now := time.Now()
	evs := []eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "hello", At: now},
		{Kind: eventlog.Failure, ID: "m1", Error: "timeout", At: now},
	}
	j := newJournal(t)
	for _, ev := range evs {
		j.Append(ev)
	}
	bots := []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: hook.URL, Key: "k"}}
	m := New(Options{Bots: bots, Log: j, State: eventlog.Replay(evs), Client: hook.Client()})
	cmd := m.retry(m.visible()[0])
	if again := m.retry(m.visible()[0]); posts.Load() != 0 || again == nil {
		t.Fatal("a second r while the retry is in flight must be refused")
	}
	m.Update(cmd())
	if posts.Load() != 1 || m.visible()[0].State != eventlog.Accepted {
		t.Fatalf("posts=%d state=%s", posts.Load(), m.visible()[0].State)
	}
	if got := kinds(t, j); got[2] != eventlog.Retry || got[3] != eventlog.Accepted {
		t.Fatalf("events=%v", got)
	}
}

func TestProgramStatusFollowsTheThreads(t *testing.T) {
	now := time.Now()
	base := []eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "hello", At: now},
		{Kind: eventlog.Accepted, ID: "m1", At: now},
	}
	cases := []struct {
		name string
		more []eventlog.Event
		want tea.ProgramState
	}{
		{"thinking", nil, tea.ProgramStateWorking},
		{"waiting", []eventlog.Event{{Kind: eventlog.StepUpdate, ID: "m1", Bot: "grok", Step: "p1", Status: string(eventlog.Waiting), At: now}}, tea.ProgramStateBlocked},
		{"answered", []eventlog.Event{{Kind: eventlog.Replied, ID: "m1", Bot: "grok", Text: "done", At: now}}, tea.ProgramStateDone},
	}
	for _, c := range cases {
		m := New(Options{Bots: []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: "http://x", Key: "k"}}, Log: newJournal(t), State: eventlog.Replay(append(append([]eventlog.Event{}, base...), c.more...))})
		if ps := m.programStatus(); ps.State != c.want || ps.App != "botline" {
			t.Errorf("%s: state=%v want %v", c.name, ps.State, c.want)
		}
	}
	m := New(Options{Log: newJournal(t)})
	m.quitting = true
	if ps := m.programStatus(); ps.State != tea.ProgramStateIdle {
		t.Fatalf("quitting must report idle, got %v", ps.State)
	}
}

func TestSRefusesWhenNoAgentIsBeside(t *testing.T) {
	called := false
	m, path := newHandoffModel(t, "block:shell", func(...string) error { called = true; return nil })
	m.inspect = func(string) (string, error) { return "", nil }
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	runCmd(m, cmd)
	if evs, _ := readAll(path); called || len(evs) != 0 {
		t.Fatalf("called=%v events=%+v", called, evs)
	}
	m.inspect = func(string) (string, error) { return "", errors.New("rex is down") }
	_, cmd = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	runCmd(m, cmd)
	if called {
		t.Fatal("an unknown target must not be sent to")
	}
}

func TestHelpNamesTheAgentBeside(t *testing.T) {
	m, _ := newHandoffModel(t, "block:agent", func(...string) error { return nil })
	m.Update(agentMsg{name: "grok"})
	if h := m.help(); !strings.Contains(h, "s → grok") {
		t.Fatalf("help=%q", h)
	}
	m.Update(agentMsg{name: ""})
	if h := m.help(); !strings.Contains(h, "s → no agent") {
		t.Fatalf("help=%q", h)
	}
}
