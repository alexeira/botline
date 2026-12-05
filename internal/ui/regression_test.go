package ui

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/store"
)

type flaky struct {
	*store.Panel
	fail bool
}

func (f *flaky) Since(a int64) ([]store.Entry, int64, error) {
	if f.fail {
		return nil, a, errors.New("database is locked")
	}
	return f.Panel.Since(a)
}
func (f *flaky) Append(ev eventlog.Event) (int64, error) {
	if f.fail {
		return 0, errors.New("disk full")
	}
	return f.Panel.Append(ev)
}

func TestErrorBannerClearsAfterAGoodPoll(t *testing.T) {
	f := &flaky{Panel: newJournal(t)}
	m := New(Options{Log: f})
	f.fail = true
	m.Update(pollMsg{})
	f.fail = false
	m.Update(pollMsg{})
	if m.lastErrMsg != "" {
		t.Fatalf("after a good poll the banner still says %q", m.lastErrMsg)
	}
}

func TestSendAbortsWhenTheStoreFails(t *testing.T) {
	f := &flaky{Panel: newJournal(t)}
	bots := []config.Bot{{ID: "g1", Name: "Grok", WebhookURL: "http://127.0.0.1:1", Key: "k"}}
	m := New(Options{Bots: bots, Log: f})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	m.msg.SetValue("hello")
	f.fail = true
	cmd := m.send()
	f.fail = false
	evs, _ := readAll(f.Panel)
	if len(m.state.Messages) == 1 && len(evs) == 0 && cmd != nil {
		t.Fatalf("store write failed, yet the message is in the timeline and the webhook call is issued; own=%v", m.own)
	}
}

func twoMsgs(t *testing.T) (*Model, *store.Panel) {
	j := newJournal(t)
	now := time.Now()
	evs := []eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "one", At: now},
		{Kind: eventlog.Accepted, ID: "m1", At: now},
		{Kind: eventlog.Sent, ID: "m2", Bot: "grok", Text: "two", At: now},
		{Kind: eventlog.Accepted, ID: "m2", At: now},
	}
	var last int64
	for _, ev := range evs {
		last, _ = j.Append(ev)
	}
	bots := []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: "http://x", Key: "k"}, {ID: "reviewer", Name: "Reviewer", Via: "grok", Color: "#ff0000"}, {ID: "reviewer2", Name: "Reviewer2", Via: "grok", Color: "#00ff00"}}
	m := New(Options{Bots: bots, Log: j, State: eventlog.Replay(evs), LastSeq: last})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	return m, j
}

func TestBotEventsKeepTheTimelineSelection(t *testing.T) {
	m, j := twoMsgs(t)
	m.focus.Set(paneTimeline)
	m.selected = 0
	j.Append(eventlog.Event{Kind: eventlog.StepUpdate, ID: "m2", Bot: "reviewer", Step: "p1", Text: "x", Status: "running", At: time.Now()})
	m.Update(pollMsg{})
	if m.selected != 0 {
		// the next x / s / c now acts on another message
		t.Fatalf("a bot step moved the selection from 0 to %d", m.selected)
	}
}

func TestMentionNeedsAWordEnd(t *testing.T) {
	m, _ := twoMsgs(t)
	got := botIDs(m.bots, m.mentionsIn("pass it to @Reviewer2"))
	if len(got) != 1 {
		t.Fatalf("@Reviewer2 mentions %v", got)
	}
}

func TestNoteWithoutMentionKeepsBaseStyle(t *testing.T) {
	m, _ := twoMsgs(t)
	plain := m.colorMentions("note: no mention", m.st.muted)
	with := m.colorMentions("note: for @Reviewer now", m.st.muted)
	t.Logf("plain=%q", plain)
	t.Logf("with=%q", with)
	if plain == "note: no mention" {
		t.Fatalf("the base style is not applied when there is no mention")
	}
}

func TestInterruptedSendFailsAtStartup(t *testing.T) {
	sent := time.Now().Add(-26 * time.Hour)
	st := eventlog.Replay([]eventlog.Event{{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "hello", At: sent}})
	m := New(Options{Bots: []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: "http://x", Key: "k"}}, Log: newJournal(t), State: st})
	rows := m.trail(m.state.Messages[0], false, time.Now())
	if rows[0].label == "enviando…" && m.running() {
		t.Fatalf("a send interrupted by a restart 26h ago still shows %q %s and keeps the spinner ticking", rows[0].label, rows[0].right)
	}
}

func TestAnswerClosesOpenSteps(t *testing.T) {
	now := time.Now().Add(-3 * time.Hour)
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "hello", At: now},
		{Kind: eventlog.Accepted, ID: "m1", At: now},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "grok", Step: "p1", Text: "searching", Status: "running", At: now},
		{Kind: eventlog.Replied, ID: "m1", Bot: "grok", Text: "done, here it is", At: now.Add(time.Minute)},
	})
	m := New(Options{Bots: []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: "http://x", Key: "k"}}, Log: newJournal(t), State: st})
	rows := m.trail(m.state.Messages[0], false, time.Now())
	for _, r := range rows {
		t.Logf("row %+v", r)
	}
	if m.running() {
		t.Fatalf("the bot answered 3h ago but the thread still shows as running: %q %s", rows[1].label, rows[1].right)
	}
}

func TestBotNameCaseMakesOneThread(t *testing.T) {
	now := time.Now()
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "hello", At: now},
		{Kind: eventlog.Accepted, ID: "m1", At: now},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Text: "searching", Status: "running", At: now},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Status: "done", At: now},
		{Kind: eventlog.Replied, ID: "m1", Bot: "Reviewer", Text: "done", At: now},
	})
	if n := len(st.Messages[0].Threads); n != 1 {
		t.Fatalf("reviewer and Reviewer resolve to the same bot in the UI but make %d threads", n)
	}
}

func TestTypedReplyWithoutBotOrTextIsRejected(t *testing.T) {
	m, _ := newTestModel(t)
	m.Update(tea.PasteMsg{Content: `@@bot {"id":"m1"}`})
	msg := m.state.Messages[0]
	if msg.State == eventlog.Replied {
		r, _ := msg.Last()
		t.Fatalf("a line with only an id marks the message answered: bot=%q text=%q", r.Bot, r.Text)
	}
}

func TestInvalidTypedPrefixLineIsTypedBack(t *testing.T) {
	m, path := newTestModel(t)
	m.focus.Set(fieldMsg)
	typeKeys(m, "@@bot is the prefix bots use")
	m.Update(holdTimeoutMsg{seq: m.holdSeq})
	t.Logf("textarea=%q capturing=%v", m.msg.Value(), m.matcher.Capturing())
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	t.Logf("after enter textarea=%q toast=%q events=%v", m.msg.Value(), m.toast.text, kinds(t, path))
	if m.msg.Value() == "" {
		t.Fatalf("the owner's line is gone")
	}
}
