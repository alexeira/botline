package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexeira/botline/internal/eventlog"
)

var (
	vesperFg     = lipgloss.Color("#FFFFFF")
	vesperMuted  = lipgloss.Color("#A0A0A0")
	vesperFaint  = lipgloss.Color("#505050")
	vesperAccent = lipgloss.Color("#FFC799")
	vesperMint   = lipgloss.Color("#99FFE4")
	vesperRed    = lipgloss.Color("#FF8080")
	vesperSel    = lipgloss.Color("#232323")
)

type styles struct {
	panel, focused       lipgloss.Style
	title, muted, faint  lipgloss.Style
	row, rowSel          lipgloss.Style
	ok, fail, wait, done lipgloss.Style
	waitOK               lipgloss.Style
	answer               lipgloss.Style
	toastOK, toastErr    lipgloss.Style
}

func newStyles() styles {
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(vesperFaint).Padding(0, 1)
	toast := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	return styles{
		panel:    box,
		focused:  box.BorderForeground(vesperAccent),
		title:    lipgloss.NewStyle().Foreground(vesperAccent).Bold(true),
		muted:    lipgloss.NewStyle().Foreground(vesperMuted),
		faint:    lipgloss.NewStyle().Foreground(vesperFaint),
		row:      lipgloss.NewStyle(),
		rowSel:   lipgloss.NewStyle().Background(vesperSel).Bold(true),
		ok:       lipgloss.NewStyle().Foreground(vesperMint),
		fail:     lipgloss.NewStyle().Foreground(vesperRed),
		wait:     lipgloss.NewStyle().Foreground(vesperMuted),
		done:     lipgloss.NewStyle().Foreground(vesperAccent),
		waitOK:   lipgloss.NewStyle().Foreground(lipgloss.Color("#FFB86C")).Bold(true),
		answer:   lipgloss.NewStyle().Foreground(vesperFg),
		toastOK:  toast.BorderForeground(vesperMint).Foreground(vesperMint),
		toastErr: toast.BorderForeground(vesperRed).Foreground(vesperRed),
	}
}

type toast struct {
	presence anim.Presence
	text     string
	style    lipgloss.Style
}

func (t *toast) show(text string, st lipgloss.Style) tea.Cmd {
	t.text, t.style = text, st
	return t.presence.ShowFor(2 * time.Second)
}

func (t *toast) layer() bloom.LayerNode {
	return bloom.Layer(bloom.Box(t.style, bloom.Text(t.text))).
		Anchor(bloom.End, bloom.End).
		Margin(1).
		Presence(t.presence, fx.Slide{From: bloom.Right}, fx.Fade{})
}

func (m *Model) View() tea.View {
	v := m.ui.View(m.w, m.h, bloom.Overlay(m.layout(), append(m.mentionLayers(), m.toast.layer())...))
	v.AltScreen = true
	v.ReportFocus = true
	v.ProgramStatus = m.programStatus()
	if !m.quitting {
		v.ProgramResume = m.resume
	}
	return v
}

// programStatus feeds Rex's tab indicator and notifications (OSC 7501).
func (m *Model) programStatus() *tea.ProgramStatus {
	ps := &tea.ProgramStatus{App: "botline", Title: "botline", State: tea.ProgramStateIdle}
	vis := m.visible()
	if m.quitting || len(vis) == 0 {
		return ps
	}
	for _, msg := range vis {
		for _, h := range msg.Threads {
			if h.Status() == eventlog.Waiting {
				ps.State, ps.Kind = tea.ProgramStateBlocked, tea.ProgramStatusKindPermission
				ps.Message = m.botName(h.Bot) + " needs your OK"
				return ps
			}
		}
	}
	if m.running() {
		ps.State, ps.Message = tea.ProgramStateWorking, "waiting for the bots"
		return ps
	}
	switch last := vis[len(vis)-1]; last.State {
	case eventlog.Replied:
		r, _ := last.Last()
		ps.State, ps.Message = tea.ProgramStateDone, "reply from "+m.botName(r.Bot)
	case eventlog.Failure:
		ps.State, ps.Message = tea.ProgramStateError, "the send failed"
	}
	return ps
}

func (m *Model) boxStyle(id bloom.ID) lipgloss.Style {
	if m.focus.Is(id) {
		return m.st.focused
	}
	return m.st.panel
}

func (m *Model) layout() bloom.Child {
	msgBox := bloom.Box(m.boxStyle(fieldMsg), bloom.Text(m.msg.View()).Cursor(m.msg.Cursor())).
		Edge(bloom.Top, bloom.Start, bloom.Text("message").Style(m.st.title)).
		Edge(bloom.Bottom, bloom.End, bloom.Text("enter newline · tab → note").Style(m.st.faint))
	if b, ok := m.sender(); ok {
		msgBox = msgBox.Edge(bloom.Top, bloom.End, bloom.Text("→ "+b.Name).Style(m.st.muted))
	}
	noteBox := bloom.Box(m.boxStyle(fieldNote), bloom.Text(m.colorMentions(m.note.View(), lipgloss.NewStyle())).Cursor(m.note.Cursor())).
		Edge(bloom.Top, bloom.Start, bloom.Text("note").Style(m.st.title)).
		Edge(bloom.Bottom, bloom.End, bloom.Text("@ bot · enter sends").Style(m.st.faint))

	return bloom.Column(
		m.collapsible(bloom.Fixed(5, msgBox).ID(fieldMsg).Focusable(), fieldMsg, 3),
		m.collapsible(bloom.Fixed(3, noteBox).ID(fieldNote).Focusable(), fieldNote, 1),
		bloom.Fill(m.timelinePane()).ID(paneTimeline).Focusable().Min(8),
		bloom.Fixed(1, bloom.Text(m.help()).Style(m.st.faint).Truncate()),
	)
}

func (m *Model) collapsible(slot bloom.SlotNode, id bloom.ID, priority int) bloom.SlotNode {
	if m.focus.Is(id) {
		return slot
	}
	return slot.Collapsible(priority)
}

func (m *Model) timelinePane() bloom.Child {
	vis := m.visible()
	var body bloom.Child = bloom.Text("no messages yet").Style(m.st.muted)
	if len(vis) > 0 {
		sel := min(max(m.selected, 0), len(vis)-1)
		body = bloom.List(len(vis), func(i int) bloom.Child {
			return m.messageRow(vis[i], i == sel, m.isExpanded(i, vis[i]))
		}).Keep(sel).Gap(1)
	}
	box := bloom.Box(m.boxStyle(paneTimeline), body).
		Edge(bloom.Top, bloom.Start, bloom.Text("timeline").Style(m.st.title))
	if n := len(m.state.Orphans); n > 0 {
		box = box.Edge(bloom.Top, bloom.End, bloom.Text(fmt.Sprintf("%d orphaned", n)).Style(m.st.fail))
	}
	if m.lastErrMsg != "" {
		box = box.Edge(bloom.Bottom, bloom.Start, bloom.Text(m.lastErrMsg).Style(m.st.fail).Truncate())
	}
	if m.serveErr != "" {
		box = box.Edge(bloom.Bottom, bloom.End, bloom.Text("⚠ "+m.serveErr).Style(m.st.fail).Truncate())
	}
	return box
}

func (m *Model) messageRow(msg eventlog.Message, selected, expanded bool) bloom.Child {
	color := vesperMuted
	if b, ok := m.bot(msg.Bot); ok && b.Color != "" {
		color = lipgloss.Color(b.Color)
	}
	bar, headSt, arrowSt, arrow := "▏", m.st.muted, m.st.muted, "▸ "
	if selected {
		bar, headSt, arrowSt = "▌", m.st.answer, m.st.title
	}
	if expanded {
		arrow = "▾ "
	}
	lines := []bloom.Child{bloom.Row(
		bloom.Fill(bloom.Text(arrowSt.Render(arrow)+headSt.Render(firstLine(msg.Text))).Truncate()),
		bloom.Text(" "+msg.SentAt.Local().Format("15:04")).Style(m.st.muted),
	)}
	if body := m.messageBody(msg.Text); expanded && body != "" {
		lines = append(lines, m.railed("│ ", m.st.answer.Render(clampLines(body, m.textWidth()-2, 12))))
	}
	if msg.Note != "" {
		lines = append(lines, m.railed("│ ", m.colorMentions(clampLines("note: "+msg.Note, m.textWidth()-2, 2), m.st.muted)))
	}
	rows := m.trail(msg, expanded, time.Now())
	for i, r := range rows {
		lines = append(lines, m.trailLine(msg, rows, i, r))
	}

	var row bloom.Child = bloom.Row(
		bloom.Fixed(2, bloom.Text(bar).Style(lipgloss.NewStyle().Foreground(color))),
		bloom.Fill(bloom.Column(lines...)),
	)
	if p, ok := m.entering[msg.ID]; ok {
		row = bloom.Present(*p, row, fx.Slide{From: bloom.Bottom, Cells: 2}, fx.Fade{})
	}
	return row
}

func (m *Model) messageBody(text string) string {
	text = strings.TrimSpace(text)
	first := firstLine(text)
	if lipglossWidth(first)+4 > m.textWidth() {
		return text
	}
	_, rest, _ := strings.Cut(text, "\n")
	return strings.TrimSpace(rest)
}

func (m *Model) railed(prefix, text string) bloom.Child {
	pw := lipglossWidth(prefix)
	wrapped := ansi.Wrap(text, max(m.textWidth()-pw, 10), " ")
	n := strings.Count(wrapped, "\n") + 1
	rail := strings.TrimSuffix(strings.Repeat(prefix+"\n", n), "\n")
	return bloom.Row(bloom.Fixed(pw, bloom.Text(rail).Style(m.st.faint)), bloom.Fill(bloom.Text(wrapped)))
}

func (m *Model) trailLine(msg eventlog.Message, rows []trailRow, i int, r trailRow) bloom.Child {
	lastTop := true
	for _, next := range rows[i+1:] {
		if next.depth == 0 {
			lastTop = false
			break
		}
	}
	var rail string
	switch {
	case r.depth == 0 && lastTop:
		rail = "╰ "
	case r.depth == 0:
		rail = "├ "
	default:
		lead := "│ "
		if lastTop {
			lead = "  "
		}
		end := true
		for _, next := range rows[i+1:] {
			if next.depth == 0 {
				break
			}
			if !next.body {
				end = false
				break
			}
		}
		switch {
		case r.body:
			rail = lead + "  "
		case end:
			rail = lead + "╰ "
		default:
			rail = lead + "├ "
		}
	}
	if r.body {
		return m.railed(rail, m.colorMentions(r.label, m.st.answer))
	}

	mark := r.mark
	if r.tone == toneRun {
		mark = spinner[m.frame%len(spinner)]
	}
	label := r.label
	if r.bot != "" {
		name := m.botName(r.bot)
		st := lipgloss.NewStyle().Bold(true)
		if b, ok := m.bot(r.bot); ok {
			st = st.Foreground(lipgloss.Color(b.Color))
		}
		label = st.Render(name) + "  " + m.toneStyle(toneMuted).Render(m.colorMentions(r.label, lipgloss.NewStyle()))
	}
	if r.strike {
		label = lipgloss.NewStyle().Strikethrough(true).Render(label)
	}
	var text bloom.Child = bloom.Text(label).Truncate()
	var markNode bloom.Child = bloom.Text(mark).Style(m.toneStyle(r.tone))
	if r.tone == toneThink {
		st := lipgloss.NewStyle().Foreground(lipgloss.Color(breathColor(breath(m.frame))))
		text = bloom.Text(st.Render(m.botName(r.bot)) + "  " + st.Render(r.label)).Truncate()
		markNode = bloom.Text(mark).Style(st)
	} else if r.tone == toneRun {
		text = bloom.Transition(float64(m.frame%24)/24, text, fx.Shimmer{Color: vesperAccent, Width: 8, From: bloom.Left})
	} else if r.bot != "" && msg.ID == m.flashID && r.bot == m.flashBot && m.flash.Animating() {
		text = bloom.Transition(m.flash.Float(), text, fx.Shimmer{Color: vesperAccent, Width: 10})
	}
	return bloom.Row(
		bloom.Fixed(lipglossWidth(rail), bloom.Text(rail).Style(m.st.faint)),
		bloom.Fixed(2, markNode),
		bloom.Fill(text),
		bloom.Text(" "+r.right).Style(m.st.muted),
	)
}

func (m *Model) toneStyle(t tone) lipgloss.Style {
	switch t {
	case toneOK:
		return m.st.ok
	case toneRun, toneThink:
		return m.st.done
	case toneWait:
		return m.st.waitOK
	case toneFail:
		return m.st.fail
	}
	return m.st.muted
}

func breath(frame int) float64 {
	return (1 + math.Sin(2*math.Pi*float64(frame)/18)) / 2
}

func breathColor(t float64) string {
	lerp := func(a, b int) int { return a + int(math.Round(float64(b-a)*t)) }
	return fmt.Sprintf("#%02X%02X%02X", lerp(0x50, 0xFF), lerp(0x50, 0xC7), lerp(0x50, 0x99))
}

func lipglossWidth(s string) int { return lipgloss.Width(s) }

func (m *Model) textWidth() int { return max(10, m.w-6) }

func (m *Model) agentName() string {
	switch {
	case m.target == "":
		return "no pane"
	case m.agent == "":
		return "no agent"
	}
	return m.agent
}

func (m *Model) help() string {
	switch m.focus.Current() {
	case fieldNote:
		return "@ mentions a bot · enter sends to " + m.senderName() + " · tab"
	case paneTimeline:
		return "↑↓ · enter opens · s → " + m.agentName() + " · c copy · r retry · x discard"
	}
	return "enter newline · tab → note · ctrl+c quit"
}

func (m *Model) resize() {
	frame := bloom.Solve(m.w, m.h, m.layout())
	if r, ok := frame.Rect(fieldMsg); ok {
		m.msg.SetWidth(max(0, r.Dx()-m.st.panel.GetHorizontalFrameSize()-1))
		m.msg.SetHeight(max(1, r.Dy()-m.st.panel.GetVerticalFrameSize()))
	}
	if r, ok := frame.Rect(fieldNote); ok {
		m.note.SetWidth(max(0, r.Dx()-m.st.panel.GetHorizontalFrameSize()-1))
	}
}
