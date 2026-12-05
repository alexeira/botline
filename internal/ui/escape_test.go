package ui

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/eventlog"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func renderTTY(t *testing.T, evs []eventlog.Event, w, h int) string {
	t.Helper()
	bots := []config.Bot{{ID: "grok", Name: "Grok", WebhookURL: "http://x", Key: "k", Color: "#ffffff"}}
	m := New(Options{Bots: bots, Log: newJournal(t), State: eventlog.Replay(evs)})
	m.focus.Set(paneTimeline)
	var out syncBuf
	p := tea.NewProgram(m, tea.WithInput(nil), tea.WithOutput(&out), tea.WithWindowSize(w, h), tea.WithoutSignals(), tea.WithColorProfile(colorprofile.TrueColor))
	go func() { time.Sleep(700 * time.Millisecond); p.Quit() }()
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestBotEscapesNeverReachTheTerminal(t *testing.T) {
	now := time.Now()
	evil := "hello \x1b]52;c;UFdORUQ=\x07 A \x1b]0;TITLE-FROM-BOT\x07 B \x1b[2J C \x1b[?1049l D \x1b]8;;http://evil.example\x07click\x1b]8;;\x07 E \x1b[5;31mRED F \x9b2J G \x08\x08 H \x1bP+q544e\x1b\\ I \x1b[6n J \x1b[21t"
	out := renderTTY(t, []eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "question", At: now},
		{Kind: eventlog.Accepted, ID: "m1", At: now},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "grok", Step: "p1", Text: "step \x1b]0;TITLE-STEP\x07 \x1b]52;c;UEFTTw==\x07", Status: "running", At: now},
		{Kind: eventlog.Replied, ID: "m1", Bot: "grok\x1b]0;TITLE-BOT\x07", Text: evil, At: now},
	}, 100, 40)
	checks := map[string]string{
		"OSC 52 clipboard write (reply)": "\x1b]52;c;UFdORUQ=",
		"OSC 52 clipboard write (step)":  "\x1b]52;c;UEFTTw==",
		"OSC 0 title (reply)":            "\x1b]0;TITLE-FROM-BOT",
		"OSC 0 title (step)":             "\x1b]0;TITLE-STEP",
		"OSC 0 title (bot field)":        "\x1b]0;TITLE-BOT",
		"OSC 8 hyperlink":                "http://evil.example",
		"blink SGR 5":                    "5;31m",
		"DCS":                            "\x1bP+q544e",
		"DSR 6n":                         "\x1b[6n",
		"window title report 21t":        "\x1b[21t",
		"raw backspace":                  "\x08\x08",
	}
	leaked := 0
	for name, needle := range checks {
		if strings.Contains(out, needle) {
			leaked++
			t.Errorf("LEAKED to terminal output: %s", name)
		} else {
			t.Logf("not in output: %s", name)
		}
	}
	for _, l := range strings.Split(out, "\x1b[") {
		if strings.Contains(l, "RED") || strings.Contains(l, "click") {
			t.Logf("fragment: %q", l)
		}
	}
	t.Logf("output bytes=%d", len(out))
}
