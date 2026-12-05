package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/webhook"
)

func newMentionModel(t *testing.T) *Model {
	t.Helper()
	log := newJournal(t)
	bots := []config.Bot{
		{ID: "grok", Name: "Grok", WebhookURL: "http://x", Key: "k", Color: "#FFC799"},
		{ID: "sen", Name: "Sentinel · Vulnerabilities", Via: "grok", Color: "#FF8080"},
		{ID: "scout", Name: "Scout", Via: "grok", Color: "#99FFE4"},
		{ID: "reviewer", Name: "Reviewer", Via: "grok", Color: "#89B4FA"},
		{ID: "neo", Name: "Neo · Neovim", Via: "grok", Color: "#A6E3A1"},
	}
	m := New(Options{Bots: bots, Log: log})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	return m
}

func press(m *Model, key string) {
	codes := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "down": tea.KeyDown, "up": tea.KeyUp, "tab": tea.KeyTab}
	m.Update(tea.KeyPressMsg{Code: codes[key]})
}

func typeAt(m *Model, s string) {
	typeKeys(m, s)
	m.Update(holdTimeoutMsg{seq: m.holdSeq})
}

func ids(m *Model, idx []int) []string {
	var out []string
	for _, i := range idx {
		out = append(out, m.bots[i].ID)
	}
	return out
}

func TestAtInTheNoteListsBotsButNotTheSender(t *testing.T) {
	m := newMentionModel(t)
	m.focus.Set(fieldNote)
	typeAt(m, "@")
	got := ids(m, m.suggestions())
	if len(got) != 4 || got[0] == "grok" {
		t.Fatalf("suggestions=%v, Grok receives everything and is never listed", got)
	}
}

func TestAtInTheMessageOpensNothing(t *testing.T) {
	m := newMentionModel(t)
	m.focus.Set(fieldMsg)
	typeAt(m, "mail to @")
	if len(m.suggestions()) != 0 {
		t.Fatal("mentions belong to the note")
	}
}

func TestTwoMentionsInTheNoteThenEnterSendsToGrok(t *testing.T) {
	m := newMentionModel(t)
	m.msg.SetValue("check this bug")
	m.focus.Set(fieldNote)
	typeAt(m, "send it to @sco")
	press(m, "enter")
	typeAt(m, "and @rev")
	if got := ids(m, m.suggestions()); len(got) == 0 || got[0] != "reviewer" {
		t.Fatalf("suggestions=%v, a name that starts with the query goes first", got)
	}
	press(m, "tab")
	if m.note.Value() != "send it to @Scout and @Reviewer " {
		t.Fatalf("note=%q", m.note.Value())
	}
	press(m, "enter")
	if len(m.state.Messages) != 1 {
		t.Fatalf("enter in the note sends, messages=%+v", m.state.Messages)
	}
	sent := m.state.Messages[0]
	if sent.Bot != "grok" || sent.Text != "check this bug" || sent.Note != "send it to @Scout and @Reviewer" {
		t.Fatalf("sent=%+v", sent)
	}
	if got := ids(m, m.mentionsIn(sent.Note)); len(got) != 2 || got[0] != "scout" || got[1] != "reviewer" {
		t.Fatalf("mentions=%v", got)
	}
}

func TestEscClosesSuggestionsAndEnterInMessageIsALineBreak(t *testing.T) {
	m := newMentionModel(t)
	m.focus.Set(fieldNote)
	typeAt(m, "@ne")
	press(m, "esc")
	if len(m.suggestions()) != 0 || m.note.Value() != "@ne" {
		t.Fatalf("note=%q suggestions=%v", m.note.Value(), m.suggestions())
	}
	m.focus.Set(fieldMsg)
	typeKeys(m, "hello")
	press(m, "enter")
	typeKeys(m, "world")
	if m.msg.Value() != "hello\nworld" || !m.focus.Is(fieldMsg) || len(m.state.Messages) != 0 {
		t.Fatalf("text=%q focus=%v messages=%d", m.msg.Value(), m.focus.Current(), len(m.state.Messages))
	}
	press(m, "tab")
	if !m.focus.Is(fieldNote) {
		t.Fatalf("tab goes to the note, focus=%v", m.focus.Current())
	}
}

func TestColorMentionsKeepsTheTextAndColorsEachBot(t *testing.T) {
	m := newMentionModel(t)
	s := "send it to @Scout and @Reviewer"
	out := m.colorMentions(s, lipgloss.NewStyle())
	if ansi.Strip(out) != s {
		t.Fatalf("text changed: %q", ansi.Strip(out))
	}
	if !strings.Contains(out, lipgloss.NewStyle().Foreground(lipgloss.Color("#99FFE4")).Render("@Scout")) ||
		!strings.Contains(out, lipgloss.NewStyle().Foreground(lipgloss.Color("#89B4FA")).Render("@Reviewer")) {
		t.Fatalf("mentions not colored: %q", out)
	}
	if plain := "no mentions"; m.colorMentions(plain, lipgloss.NewStyle()) != plain {
		t.Fatal("text without mentions stays as is")
	}
}

func TestBotLookupAcceptsTheNameAGrokReplyUses(t *testing.T) {
	m := newMentionModel(t)
	for in, want := range map[string]string{"scout": "scout", "Scout": "scout", "Reviewer": "reviewer", "neo": "neo", "sentinel": "sen"} {
		b, ok := m.bot(in)
		if !ok || b.ID != want {
			t.Errorf("bot(%q)=%q %v, want %q", in, b.ID, ok, want)
		}
	}
	if _, ok := m.bot("nobody"); ok {
		t.Error("unknown name must not match")
	}
}

func TestWebhookJSONHasAnEmptyMentionsList(t *testing.T) {
	m := newMentionModel(t)
	data, err := json.Marshal(webhook.Payload{ID: "x", Bot: "grok", Mentions: botIDs(m.bots, m.mentionsIn("no mentions here"))})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"mentions":[]`) {
		t.Fatalf("payload=%s", data)
	}
}
