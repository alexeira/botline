package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/store"
	"github.com/alexeira/botline/internal/webhook"
)

func newHandoffModel(t *testing.T, claude string, run func(...string) error) (*Model, *store.Panel) {
	t.Helper()
	path := newJournal(t)
	log := path
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "check this bug", Note: "pass it to @Reviewer", At: time.Now()},
		{Kind: eventlog.Replied, ID: "m1", Bot: "reviewer", Text: "The bug is in view.go", At: time.Now()},
	})
	bots := []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: "http://x", Key: "k"}, {ID: "reviewer", Name: "Reviewer", Via: "grok"}}
	m := New(Options{Bots: bots, Log: log, State: st, Target: claude, Run: run})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	m.focus.Set(paneTimeline)
	return m, path
}

func runCmd(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			runCmd(m, c)
		}
		return
	}
	if msg != nil {
		m.Update(msg)
	}
}

func TestSKeySendsTheThreadToClaude(t *testing.T) {
	var args []string
	m, path := newHandoffModel(t, "block:claude", func(a ...string) error {
		if args == nil {
			args = a
		}
		return nil
	})
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	runCmd(m, cmd)
	if len(args) != 4 || args[2] != "block:claude" {
		t.Fatalf("args=%q", args)
	}
	for _, want := range []string{"check this bug", "pass it to @Reviewer", "Reviewer", "The bug is in view.go"} {
		if !strings.Contains(args[3], want) {
			t.Errorf("paste lacks %q: %q", want, args[3])
		}
	}
	evs, _ := readAll(path)
	if len(evs) != 1 || evs[0].Kind != eventlog.Shared || evs[0].ID != "m1" {
		t.Fatalf("events=%+v", evs)
	}
}

func TestSKeyWithoutClaudeSessionSendsNothing(t *testing.T) {
	called := false
	m, path := newHandoffModel(t, "", func(...string) error { called = true; return nil })
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	runCmd(m, cmd)
	evs, _ := readAll(path)
	if called || len(evs) != 0 {
		t.Fatalf("called=%v events=%+v", called, evs)
	}
}

func TestSendTellsTheBotWhereToReply(t *testing.T) {
	var got webhook.Payload
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer hook.Close()
	bots := []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: hook.URL, Key: "k"}, {ID: "reviewer", Name: "Reviewer", Via: "grok"}}
	m := New(Options{Bots: bots, Log: newJournal(t), Client: hook.Client(), ReplyURL: "http://100.1.2.3:7298"})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	m.msg.SetValue("hello")
	m.note.SetValue("for @Reviewer")
	runCmd(m, m.send())
	if got.ReplyURL != "http://100.1.2.3:7298" || len(got.Mentions) != 1 || got.Mentions[0] != "reviewer" || got.Bot != "grok" {
		t.Fatalf("payload=%+v", got)
	}
}
