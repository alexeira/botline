package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/store"
)

func newTestModel(t *testing.T) (*Model, *store.Panel) {
	t.Helper()
	path := newJournal(t)
	log := path
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "g1", Text: "hello", At: time.Now()},
		{Kind: eventlog.Accepted, ID: "m1", At: time.Now()},
	})
	m := New(Options{Bots: []config.Bot{{ID: "g1", Name: "Grok", WebhookURL: "http://x", Key: "k"}}, Log: log, State: st})
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 40})
	return m, path
}

func typeKeys(m *Model, s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func kinds(t *testing.T, path *store.Panel) []eventlog.Kind {
	t.Helper()
	evs, err := readAll(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []eventlog.Kind
	for _, ev := range evs {
		out = append(out, ev.Kind)
	}
	return out
}

func TestTypedReplyInTimelineIsNotTakenAsCommands(t *testing.T) {
	m, path := newTestModel(t)
	m.focus.Set(paneTimeline)
	typeKeys(m, `@@bot {"id":"m1","bot":"g1","text":"with c and x inside"}`)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	got := kinds(t, path)
	if len(got) != 1 || got[0] != eventlog.Replied {
		t.Fatalf("events=%v, want only replied (no discarded from the x)", got)
	}
	if r, _ := m.state.Messages[0].Last(); r.Text != "with c and x inside" {
		t.Fatalf("reply=%q", r.Text)
	}
}

func TestPastedReplyIsRecordedAndTheRestIsTyped(t *testing.T) {
	m, path := newTestModel(t)
	m.focus.Set(fieldMsg)
	m.Update(tea.PasteMsg{Content: "@@bot {\"id\":\"m1\",\"bot\":\"g1\",\"text\":\"ok\"}\nmy text"})
	if got := kinds(t, path); len(got) != 1 || got[0] != eventlog.Replied {
		t.Fatalf("events=%v", got)
	}
	if m.msg.Value() != "my text" {
		t.Fatalf("textarea=%q", m.msg.Value())
	}
}

func TestHeldAtSignIsTypedAfterTheTimeout(t *testing.T) {
	m, _ := newTestModel(t)
	m.focus.Set(fieldMsg)
	typeKeys(m, "a@")
	if m.msg.Value() != "a" {
		t.Fatalf("textarea=%q, the @ must be held", m.msg.Value())
	}
	m.Update(holdTimeoutMsg{seq: m.holdSeq})
	if m.msg.Value() != "a@" {
		t.Fatalf("textarea=%q, the @ must be typed after the timeout", m.msg.Value())
	}
}

func TestViewReportsResumeUntilDeliberateQuit(t *testing.T) {
	m, _ := newTestModel(t)
	m.resume = &tea.ProgramResume{Args: []string{"/bin/botline", "--panel", "p"}}
	if m.View().ProgramResume == nil {
		t.Fatal("running view must report resume")
	}
	m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if m.View().ProgramResume != nil {
		t.Fatal("after ctrl+c the view must clear resume")
	}
}

func TestClipReplacesTheMessageAndFocusesIt(t *testing.T) {
	m, path := newTestModel(t)
	m.focus.Set(paneTimeline)
	m.msg.SetValue("old text")
	m.Update(clipMsg{text: "copied from the chat"})
	if m.msg.Value() != "copied from the chat" {
		t.Fatalf("textarea=%q", m.msg.Value())
	}
	if !m.focus.Is(fieldMsg) {
		t.Fatalf("focus=%v", m.focus.Current())
	}
	evs, _ := readAll(path)
	if len(evs) == 0 || evs[len(evs)-1].Kind != eventlog.Draft || evs[len(evs)-1].Text != "copied from the chat" {
		t.Fatalf("the copy must be saved as the draft, events=%+v", evs)
	}
}

func TestOwnCopyDoesNotComeBackIntoTheMessage(t *testing.T) {
	m, _ := newTestModel(t)
	m.Update(clipMsg{text: "x"})
	m.Update(eventlogReply(m, "the reply"))
	m.focus.Set(paneTimeline)
	m.msg.SetValue("mine")
	m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	m.Update(clipMsg{text: "the reply"})
	if m.msg.Value() != "mine" {
		t.Fatalf("textarea=%q, the panel's own c copy must be ignored", m.msg.Value())
	}
	m.Update(clipMsg{text: "the reply"})
	if m.msg.Value() != "the reply" {
		t.Fatalf("textarea=%q, a later copy of the same text is the owner's", m.msg.Value())
	}
}

func eventlogReply(m *Model, text string) tea.Msg {
	return tea.PasteMsg{Content: `@@bot {"id":"m1","bot":"g1","text":"` + text + `"}`}
}
