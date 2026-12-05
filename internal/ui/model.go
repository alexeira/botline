package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/handoff"
	"github.com/alexeira/botline/internal/inbound"
	"github.com/alexeira/botline/internal/report"
	"github.com/alexeira/botline/internal/store"
	"github.com/alexeira/botline/internal/webhook"
)

const (
	fieldMsg     bloom.ID = "message"
	fieldNote    bloom.ID = "note"
	paneTimeline bloom.ID = "timeline"

	holdTimeout   = 40 * time.Millisecond
	draftDebounce = 700 * time.Millisecond
)

type Options struct {
	Bots    []config.Bot
	Log     Journal
	LastSeq int64
	State   eventlog.State
	Preload *string
	Origin  webhook.Origin
	Resume  *tea.ProgramResume
	Client  *http.Client

	Clips <-chan string

	Target     string
	Run        handoff.Runner
	Foreground handoff.Inspector
	ReplyURL   string
	// Serving reports the reply server: "" while it listens, otherwise why not.
	Serving <-chan string
}

type Journal interface {
	Append(eventlog.Event) (int64, error)
	Since(after int64) ([]store.Entry, int64, error)
}

const pollEvery = 300 * time.Millisecond

type Model struct {
	ui    *bloom.Root
	focus bloom.Focus
	st    styles
	w, h  int

	msg  textarea.Model
	note textinput.Model

	bots []config.Bot

	log      Journal
	lastSeq  int64
	own      map[int64]bool
	state    eventlog.State
	selected int

	matcher  inbound.Matcher
	holdSeq  int
	draftSeq int
	saved    eventlog.Event

	toast    toast
	flash    anim.Value
	flashID  string
	flashBot string
	frame    int
	ticking  bool
	expanded map[string]bool
	flight   map[string]bool
	target   string
	agent    string
	run      handoff.Runner
	inspect  handoff.Inspector
	sharing  bool
	replyURL string
	serving  <-chan string
	serveErr string
	armedX   string
	entering map[string]*anim.Presence
	origin   webhook.Origin
	resume   *tea.ProgramResume
	client   *http.Client
	clips    <-chan string
	copied   string
	quitting bool

	mentionSel       int
	mentionDismissed bool
	dismissedAt      string
	lastErrMsg       string
}

type sentMsg struct {
	id  string
	err error
}

type holdTimeoutMsg struct{ seq int }

type draftTickMsg struct{ seq int }

type spinTickMsg struct{}

type pollMsg struct{}

func poll() tea.Cmd { return tea.Tick(pollEvery, func(time.Time) tea.Msg { return pollMsg{} }) }

type sharedMsg struct {
	id  string
	err error
}

type clipMsg struct{ text string }

type servingMsg struct{ status string }

func waitServing(ch <-chan string) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		status, ok := <-ch
		if !ok {
			return nil
		}
		return servingMsg{status}
	}
}

type disarmMsg struct{ id string }

type agentMsg struct{ name string }

const agentEvery = 5 * time.Second

// watchAgent asks Rex which agent runs beside the panel, now and then again
// every few seconds, so the help line follows a harness change in that pane.
func (m *Model) watchAgent(after time.Duration) tea.Cmd {
	if m.target == "" || m.inspect == nil {
		return nil
	}
	inspect, block := m.inspect, m.target
	return tea.Tick(after, func(time.Time) tea.Msg {
		name, _ := inspect(block)
		return agentMsg{name}
	})
}

func waitClip(ch <-chan string) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		text, ok := <-ch
		if !ok {
			return nil
		}
		return clipMsg{text}
	}
}

func New(o Options) *Model {
	m := &Model{
		st:       newStyles(),
		bots:     o.Bots,
		log:      o.Log,
		lastSeq:  o.LastSeq,
		own:      map[int64]bool{},
		state:    o.State,
		origin:   o.Origin,
		resume:   o.Resume,
		client:   o.Client,
		clips:    o.Clips,
		saved:    o.State.Draft,
		entering: map[string]*anim.Presence{},
		expanded: map[string]bool{},
		flight:   map[string]bool{},
		target:   o.Target,
		replyURL: o.ReplyURL,
		run:      o.Run,
		inspect:  o.Foreground,
		serving:  o.Serving,
		flash:    anim.NewValue(1, anim.Duration(600*time.Millisecond), anim.Ease(anim.Linear)),
		toast:    toast{presence: anim.NewPresence()},
	}
	m.ui = bloom.New(bloom.WithFocus(&m.focus))

	m.msg = textarea.New()
	m.msg.Placeholder = "Text for the bot…"
	m.msg.ShowLineNumbers = false
	m.msg.Prompt = ""
	m.msg.SetVirtualCursor(false)
	m.msg.KeyMap.InsertNewline.SetKeys("enter", "ctrl+j", "alt+enter")
	m.msg.Focus()

	m.note = textinput.New()
	m.note.Prompt = ""
	m.note.Placeholder = "Optional note"
	m.note.SetVirtualCursor(false)
	m.note.Focus()

	m.msg.SetValue(o.State.Draft.Text)
	m.note.SetValue(o.State.Draft.Note)
	if o.Preload != nil {
		m.msg.SetValue(*o.Preload)
	}

	m.closeInterrupted()
	m.selected = len(m.visible()) - 1
	m.focus.Set(fieldMsg)
	return m
}

// closeInterrupted fails the sends that never got an outcome: the process
// that made the request is gone, so nothing else will ever close them.
func (m *Model) closeInterrupted() {
	for _, msg := range m.state.Messages {
		if msg.State == eventlog.Sent {
			m.record(eventlog.Event{Kind: eventlog.Failure, ID: msg.ID, Error: "interrupted: the panel closed before it knew whether the bot got it (r retries)"})
		}
	}
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), waitClip(m.clips), waitServing(m.serving), poll(), m.watchAgent(0))
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.resize()
	case tea.PasteMsg:
		replies, rest := inbound.SplitPaste(msg.Content)
		for _, r := range replies {
			cmds = append(cmds, m.receive(r))
		}
		if rest != "" {
			cmds = append(cmds, m.toFocused(tea.PasteMsg{Content: rest}))
		}
		return m, tea.Batch(append(cmds, m.ui.Update(msg), m.spin())...)
	case tea.KeyPressMsg:
		cmd := m.handleKey(msg)
		return m, tea.Batch(cmd, m.ui.Update(msg), m.spin())
	case holdTimeoutMsg:
		if msg.seq == m.holdSeq && m.matcher.Holding() && !m.matcher.Capturing() {
			cmds = append(cmds, m.typeText(m.matcher.Flush()))
		}
	case clipMsg:
		cmds = append(cmds, m.takeClip(msg.text), waitClip(m.clips))
	case servingMsg:
		m.serveErr = msg.status
		cmds = append(cmds, waitServing(m.serving))
	case agentMsg:
		m.agent = msg.name
		cmds = append(cmds, m.watchAgent(agentEvery))
	case disarmMsg:
		if m.armedX == msg.id {
			m.armedX = ""
		}
	case sharedMsg:
		m.sharing = false
		if msg.err != nil {
			cmds = append(cmds, m.toast.show("✗ could not send: "+msg.err.Error(), m.st.toastErr))
		} else {
			m.record(eventlog.Event{Kind: eventlog.Shared, ID: msg.id, Bot: m.agent, Text: m.target})
			cmds = append(cmds, m.toast.show("↗ sent to "+m.agentName(), m.st.toastOK))
		}
	case pollMsg:
		cmds = append(cmds, m.pull(), poll())
	case spinTickMsg:
		m.frame++
		m.ticking = false
	case draftTickMsg:
		if msg.seq == m.draftSeq {
			m.saveDraft()
		}
	case sentMsg:
		m.flight[msg.id] = false
		if msg.err != nil {
			m.record(eventlog.Event{Kind: eventlog.Failure, ID: msg.id, Error: msg.err.Error()})
			cmds = append(cmds, m.toast.show("✗ send failed", m.st.toastErr))
		} else {
			m.record(eventlog.Event{Kind: eventlog.Accepted, ID: msg.id})
		}
	}
	cmds = append(cmds, m.animate(msg), m.ui.Update(msg), m.spin())
	return m, tea.Batch(cmds...)
}

func (m *Model) animate(msg tea.Msg) tea.Cmd {
	anims := []anim.Animation{&m.flash, &m.toast.presence}
	for id, p := range m.entering {
		if !p.Animating() && p.Shown() {
			delete(m.entering, id)
			continue
		}
		anims = append(anims, p)
	}
	return anim.Update(msg, anims...)
}

func (m *Model) handleKey(k tea.KeyPressMsg) tea.Cmd {
	plain := k.Text != "" && k.Mod&^tea.ModShift == 0
	if plain {
		res := m.matcher.Key(k.Text, false)
		var cmds []tea.Cmd
		if res.Release != "" {
			cmds = append(cmds, m.typeText(res.Release))
		}
		if m.matcher.Holding() && !m.matcher.Capturing() {
			m.holdSeq++
			seq := m.holdSeq
			cmds = append(cmds, tea.Tick(holdTimeout, func(time.Time) tea.Msg { return holdTimeoutMsg{seq} }))
		}
		return tea.Batch(cmds...)
	}

	if k.String() == "enter" && m.matcher.Holding() {
		res := m.matcher.Key("", true)
		if res.Line != "" {
			return m.receiveLine(res.Line)
		}
		return tea.Batch(m.typeText(res.Release), m.command(k))
	}

	var cmds []tea.Cmd
	if m.matcher.Holding() {
		cmds = append(cmds, m.typeText(m.matcher.Cancel()))
	}
	return tea.Batch(append(cmds, m.command(k))...)
}

func (m *Model) takeClip(text string) tea.Cmd {
	if text == m.copied {
		m.copied = ""
		return nil
	}
	m.msg.SetValue(text)
	m.focus.Set(fieldMsg)
	m.saveDraft()
	return m.toast.show("✓ clipboard text in the message", m.st.toastOK)
}

func (m *Model) receiveLine(line string) tea.Cmd {
	r, ok, err := inbound.ParseLine(line)
	if !ok {
		return m.typeText(line)
	}
	if err != nil {
		return tea.Batch(m.typeText(line), m.toast.show("✗ invalid reply: "+err.Error(), m.st.toastErr))
	}
	return m.receive(r)
}

func (m *Model) receive(r inbound.Reply) tea.Cmd {
	var ev eventlog.Event
	var err error
	if r.IsStep() {
		var status eventlog.StepStatus
		if status, err = report.Status(r.Status); err == nil {
			ev, err = report.StepEvent(r.ID, r.Bot, r.Step, r.Title, status)
		}
	} else {
		ev, err = report.ReplyEvent(r.ID, r.Bot, r.Text, r.ReplyID)
	}
	if err != nil {
		return m.toast.show("✗ invalid reply: "+err.Error(), m.st.toastErr)
	}
	if !m.record(ev) {
		return nil
	}
	return m.feedback(ev)
}

func (m *Model) pull() tea.Cmd {
	entries, last, err := m.log.Since(m.lastSeq)
	switch {
	case errors.Is(err, store.ErrCorrupt):
		m.lastErrMsg = "skipped unreadable events: " + err.Error()
	case err != nil:
		m.lastErrMsg = "could not read the log: " + err.Error()
		return nil
	case m.lastErrMsg != "" && strings.HasPrefix(m.lastErrMsg, "could not"):
		m.lastErrMsg = ""
	}
	m.lastSeq = last
	var cmds []tea.Cmd
	for _, e := range entries {
		if m.own[e.Seq] {
			delete(m.own, e.Seq)
			continue
		}
		if m.state.Apply(e.Event) {
			cmds = append(cmds, m.feedback(e.Event))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) feedback(ev eventlog.Event) tea.Cmd {
	if ev.Kind != eventlog.Replied && ev.Kind != eventlog.StepUpdate {
		return nil
	}
	vis := m.visible()
	for i, msg := range vis {
		if msg.ID != ev.ID {
			continue
		}
		if !m.focus.Is(paneTimeline) {
			m.selected = i
		}
		switch {
		case ev.Kind == eventlog.StepUpdate && ev.Status == string(eventlog.Waiting):
			return m.toast.show("⏸ "+m.botName(ev.Bot)+" needs your OK", m.st.toastErr)
		case ev.Kind == eventlog.StepUpdate:
			return nil
		}
		m.flashID, m.flashBot = ev.ID, ev.Bot
		return tea.Batch(m.flash.Play(0, 1), m.toast.show("● reply from "+m.botName(ev.Bot), m.st.toastOK))
	}
	return m.toast.show("reply for an unknown message", m.st.toastErr)
}

func (m *Model) share(msg eventlog.Message) tea.Cmd {
	if m.target == "" || m.run == nil {
		return m.toast.show("open the panel with ctrl+a b from your agent's pane", m.st.toastErr)
	}
	if m.sharing {
		return m.toast.show("still sending to "+m.agentName()+"…", m.st.toastErr)
	}
	m.sharing = true
	text, run, inspect, block, id := m.compose(msg), m.run, m.inspect, m.target, msg.ID
	return func() tea.Msg { return sharedMsg{id: id, err: handoff.Send(run, inspect, block, text)} }
}

func (m *Model) compose(msg eventlog.Message) string {
	var b strings.Builder
	b.WriteString("botline thread (" + m.botName(msg.Bot) + ", " + msg.SentAt.Local().Format("15:04") + ")\n\n")
	b.WriteString("Message:\n" + strings.TrimSpace(msg.Text) + "\n")
	if msg.Note != "" {
		b.WriteString("Note: " + msg.Note + "\n")
	}
	for _, r := range msg.Replies {
		b.WriteString("\n" + m.botName(r.Bot) + " (" + r.At.Local().Format("15:04") + "):\n" + strings.TrimSpace(r.Text) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m *Model) isExpanded(i int, msg eventlog.Message) bool {
	if v, ok := m.expanded[msg.ID]; ok {
		return v
	}
	return i == len(m.visible())-1
}

func (m *Model) running() bool {
	now := time.Now()
	for _, msg := range m.visible() {
		for _, r := range m.trail(msg, false, now) {
			if r.tone == toneRun || r.tone == toneThink {
				return true
			}
		}
	}
	return false
}

func (m *Model) spin() tea.Cmd {
	if m.ticking || !m.running() {
		return nil
	}
	m.ticking = true
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinTickMsg{} })
}

func (m *Model) typeText(s string) tea.Cmd {
	var cmds []tea.Cmd
	for _, r := range s {
		cmds = append(cmds, m.command(tea.KeyPressMsg{Code: r, Text: string(r)}))
	}
	return tea.Batch(cmds...)
}

func (m *Model) command(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "ctrl+c", "ctrl+q":
		m.saveDraft()
		m.quitting = true
		return tea.Quit
	}
	if m.focus.Is(fieldNote) {
		if cmd, ok := m.mentionKey(k); ok {
			return cmd
		}
	}
	switch k.String() {
	case "tab":
		m.cycleFocus(1)
		return nil
	case "shift+tab":
		m.cycleFocus(-1)
		return nil
	}
	switch m.focus.Current() {
	case fieldMsg:
		return m.edit(k)
	case fieldNote:
		if k.String() == "enter" {
			return m.send()
		}
		return m.edit(k)
	case paneTimeline:
		return m.timelineKey(k)
	}
	return nil
}

var focusOrder = []bloom.ID{fieldMsg, fieldNote, paneTimeline}

func (m *Model) cycleFocus(step int) {
	i := 0
	for j, id := range focusOrder {
		if m.focus.Is(id) {
			i = j
		}
	}
	m.focus.Set(focusOrder[(i+step+len(focusOrder))%len(focusOrder)])
}

func (m *Model) toFocused(msg tea.Msg) tea.Cmd {
	switch m.focus.Current() {
	case fieldMsg, fieldNote:
		return m.edit(msg)
	}
	return nil
}

func (m *Model) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if m.focus.Current() == fieldNote {
		m.note, cmd = m.note.Update(msg)
	} else {
		m.msg, cmd = m.msg.Update(msg)
	}
	m.draftSeq++
	seq := m.draftSeq
	return tea.Batch(cmd, tea.Tick(draftDebounce, func(time.Time) tea.Msg { return draftTickMsg{seq} }))
}

func (m *Model) timelineKey(k tea.KeyPressMsg) tea.Cmd {
	vis := m.visible()
	switch k.String() {
	case "up", "k":
		m.selected = max(m.selected-1, 0)
	case "down", "j":
		m.selected = min(m.selected+1, len(vis)-1)
	case "enter", "space":
		if m.selected >= 0 && m.selected < len(vis) {
			m.expanded[vis[m.selected].ID] = !m.isExpanded(m.selected, vis[m.selected])
		}
	case "c":
		if m.selected >= 0 && m.selected < len(vis) && vis[m.selected].State == eventlog.Replied {
			r, _ := vis[m.selected].Last()
			m.copied = r.Text
			return tea.Batch(tea.SetClipboard(m.copied), m.toast.show("✓ copied", m.st.toastOK))
		}
	case "s":
		if m.selected >= 0 && m.selected < len(vis) {
			return m.share(vis[m.selected])
		}
	case "r":
		if m.selected >= 0 && m.selected < len(vis) {
			return m.retry(vis[m.selected])
		}
	case "x":
		if m.selected < 0 || m.selected >= len(vis) {
			return nil
		}
		id := vis[m.selected].ID
		if m.armedX != id {
			m.armedX = id
			return tea.Batch(m.toast.show("x again to discard", m.st.toastErr),
				tea.Tick(confirmWindow, func(time.Time) tea.Msg { return disarmMsg{id} }))
		}
		m.armedX = ""
		m.record(eventlog.Event{Kind: eventlog.Discarded, ID: id})
		m.selected = min(m.selected, len(m.visible())-1)
		return m.toast.show("discarded", m.st.toastOK)
	}
	return nil
}

const confirmWindow = 2 * time.Second

// retry sends a failed message again under the same id, so an answer to the
// first attempt still lands on it.
func (m *Model) retry(msg eventlog.Message) tea.Cmd {
	if msg.State != eventlog.Failure || m.flight[msg.ID] {
		return m.toast.show("only a failed send can be retried", m.st.toastErr)
	}
	bot, ok := m.bot(msg.Bot)
	if !ok {
		return m.toast.show("bot "+msg.Bot+" is no longer in bots.json", m.st.toastErr)
	}
	if !m.record(eventlog.Event{Kind: eventlog.Retry, ID: msg.ID}) {
		return m.toast.show("✗ could not save the retry", m.st.toastErr)
	}
	return m.post(bot, webhook.Payload{ID: msg.ID, Bot: bot.ID, Text: msg.Text, Note: msg.Note, Mentions: botIDs(m.bots, m.mentionsIn(msg.Note)), Origin: m.origin, ReplyURL: m.replyURL})
}

func (m *Model) post(bot config.Bot, payload webhook.Payload) tea.Cmd {
	m.flight[payload.ID] = true
	client := m.client
	return func() tea.Msg {
		return sentMsg{id: payload.ID, err: webhook.Send(context.Background(), client, bot, payload)}
	}
}

func (m *Model) send() tea.Cmd {
	text := strings.TrimSpace(m.msg.Value())
	if text == "" {
		m.focus.Set(fieldMsg)
		return m.toast.show("write some text first", m.st.toastErr)
	}
	bot, ok := m.sender()
	if !ok {
		return m.toast.show("bots.json has no bot with a webhook", m.st.toastErr)
	}
	id := newID()
	note := strings.TrimSpace(m.note.Value())
	if !m.record(eventlog.Event{Kind: eventlog.Sent, ID: id, Bot: bot.ID, Text: text, Note: note}) {
		return m.toast.show("✗ could not save: not sent", m.st.toastErr)
	}
	m.msg.Reset()
	m.note.Reset()
	m.saveDraft()
	m.selected = len(m.visible()) - 1
	m.focus.Set(paneTimeline)

	p := anim.NewPresence(anim.Duration(350 * time.Millisecond))
	m.entering[id] = &p

	payload := webhook.Payload{ID: id, Bot: bot.ID, Text: text, Note: note, Mentions: botIDs(m.bots, m.mentionsIn(note)), Origin: m.origin, ReplyURL: m.replyURL}
	return tea.Batch(p.Show(), m.post(bot, payload))
}

// record stores an event and applies it. The state only changes when the
// store took the event, so the panel never shows what a restart would lose.
func (m *Model) record(ev eventlog.Event) bool {
	ev.At = time.Now().UTC()
	seq, err := m.log.Append(ev)
	if err != nil {
		m.lastErrMsg = "could not write the log: " + err.Error()
		return false
	}
	if strings.HasPrefix(m.lastErrMsg, "could not") {
		m.lastErrMsg = ""
	}
	m.own[seq] = true
	return m.state.Apply(ev)
}

func (m *Model) saveDraft() {
	d := eventlog.Event{Kind: eventlog.Draft, Text: m.msg.Value(), Note: m.note.Value()}
	if d.Text == m.saved.Text && d.Note == m.saved.Note {
		return
	}
	m.record(d)
	m.saved = d
}

func (m *Model) visible() []eventlog.Message {
	var out []eventlog.Message
	for _, msg := range m.state.Messages {
		if !msg.Discarded {
			out = append(out, msg)
		}
	}
	return out
}

func (m *Model) botName(id string) string {
	if b, ok := m.bot(id); ok {
		return b.Name
	}
	return id
}

func (m *Model) bot(id string) (config.Bot, bool) {
	for _, b := range m.bots {
		if b.ID == id {
			return b, true
		}
	}
	key := nameKey(id)
	for _, b := range m.bots {
		if nameKey(b.Name) == key {
			return b, true
		}
	}
	return config.Bot{}, false
}

func nameKey(s string) string {
	s, _, _ = strings.Cut(s, " · ")
	return strings.ToLower(strings.ReplaceAll(s, " ", ""))
}

func newID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "m-" + time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b[:])
}
