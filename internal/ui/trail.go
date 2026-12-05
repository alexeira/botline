package ui

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/alexeira/botline/internal/eventlog"
)

type tone int

const (
	toneOK tone = iota
	toneRun
	toneWait
	toneFail
	toneMuted
	toneThink
)

const waitLimit = 10 * time.Minute

type trailRow struct {
	depth  int
	mark   string
	tone   tone
	bot    string
	label  string
	right  string
	body   bool
	strike bool
}

const maxSteps = 6

var spinner = []string{"◐", "◓", "◑", "◒"}

func (m *Model) trail(msg eventlog.Message, expanded bool, now time.Time) []trailRow {
	var rows []trailRow
	switch {
	case msg.State == eventlog.Failure:
		return append(rows, trailRow{mark: "✗", tone: toneFail, label: "failed: " + msg.Error})
	case msg.AcceptedAt.IsZero() && msg.State == eventlog.Sent:
		rows = append(rows, trailRow{mark: "◐", tone: toneRun, label: "sending…", right: fmtDur(now.Sub(msg.SentAt))})
	default:
		right := ""
		if !msg.AcceptedAt.IsZero() {
			right = fmtDur(msg.AcceptedAt.Sub(msg.SentAt))
		}
		rows = append(rows, trailRow{mark: "✓", tone: toneOK, label: "sent · accepted", right: right})
	}
	for _, h := range msg.Threads {
		rows = append(rows, m.threadRows(msg, h, expanded, now)...)
	}
	rows = append(rows, m.pendingRows(msg, now)...)
	for _, c := range msg.Handoffs {
		rows = append(rows, trailRow{mark: "↗", tone: toneMuted, label: "sent to " + cmp.Or(c.App, "Claude"), right: c.At.Local().Format("15:04")})
	}
	return rows
}

func (m *Model) pendingRows(msg eventlog.Message, now time.Time) []trailRow {
	if msg.State == eventlog.Failure || msg.AcceptedAt.IsZero() {
		return nil
	}
	gaveUp := now.Sub(msg.AcceptedAt) > waitLimit
	pending := func(bot, label, right string) trailRow {
		if gaveUp {
			return trailRow{mark: "○", tone: toneMuted, bot: bot, label: "no reply"}
		}
		return trailRow{mark: "◌", tone: toneThink, bot: bot, label: label, right: right}
	}
	var rows []trailRow
	if len(msg.Threads) == 0 {
		rows = append(rows, pending(msg.Bot, "thinking…", fmtDur(now.Sub(msg.AcceptedAt))))
	}
	for _, i := range m.mentionsIn(msg.Note) {
		if !m.hasThread(msg, m.bots[i].ID) {
			rows = append(rows, pending(m.bots[i].ID, "waiting…", ""))
		}
	}
	return rows
}

func (m *Model) hasThread(msg eventlog.Message, id string) bool {
	for _, h := range msg.Threads {
		if b, ok := m.bot(h.Bot); ok && b.ID == id {
			return true
		}
	}
	return false
}

func (m *Model) threadRows(msg eventlog.Message, h eventlog.Thread, expanded bool, now time.Time) []trailRow {
	row := trailRow{bot: h.Bot}
	current, hasCurrent := h.Current()
	switch h.Status() {
	case eventlog.Done:
		r := h.Replies[len(h.Replies)-1]
		row.mark, row.tone, row.label, row.right = "✓", toneOK, firstLine(r.Text), fmtDur(r.At.Sub(msg.SentAt))
	case eventlog.Waiting:
		row.mark, row.tone, row.label = "⏸", toneWait, "Needs your OK"
		if hasCurrent && current.Title != "" {
			row.label += ": " + current.Title
		}
	case eventlog.Failed:
		row.mark, row.tone, row.label = "✗", toneFail, "failed"
		if last := h.Steps[len(h.Steps)-1]; last.Title != "" {
			row.label += ": " + last.Title
		}
	case eventlog.Queued, eventlog.Declined, eventlog.Stopped:
		st := h.Status()
		row.mark, row.tone, row.label, row.strike = quietMark[st], toneMuted, quietLabel[st], st == eventlog.Declined
		if last := h.Steps[len(h.Steps)-1]; last.Title != "" {
			row.label += ": " + last.Title
		}
	default:
		row.mark, row.tone, row.label = "◐", toneRun, "working…"
		if hasCurrent && current.Title != "" {
			row.label = current.Title + "…"
		}
		if len(h.Steps) > 0 {
			row.right = fmtDur(now.Sub(h.Steps[0].Start))
		}
	}
	rows := []trailRow{row}

	open := h.Status() == eventlog.Running || expanded
	if open && len(h.Steps) > 0 {
		steps := h.Steps
		if len(steps) > maxSteps {
			hidden := len(steps) - (maxSteps - 1)
			rows = append(rows, trailRow{depth: 1, mark: "⋯", tone: toneMuted, label: fmt.Sprintf("+%d earlier", hidden)})
			steps = steps[hidden:]
		}
		for _, e := range steps {
			rows = append(rows, stepRow(e, now))
		}
	}
	if expanded {
		for _, r := range h.Replies {
			rows = append(rows, trailRow{depth: 1, body: true, label: r.Text})
		}
	}
	return rows
}

var (
	quietMark  = map[eventlog.StepStatus]string{eventlog.Queued: "○", eventlog.Declined: "–", eventlog.Stopped: "■"}
	quietLabel = map[eventlog.StepStatus]string{eventlog.Queued: "queued", eventlog.Declined: "declined", eventlog.Stopped: "stopped"}
)

func stepRow(e eventlog.Step, now time.Time) trailRow {
	r := trailRow{depth: 1, label: e.Title}
	switch e.Status {
	case eventlog.Queued, eventlog.Declined, eventlog.Stopped:
		r.mark, r.tone, r.label, r.strike = quietMark[e.Status], toneMuted, quietLabel[e.Status]+": "+e.Title, e.Status == eventlog.Declined
	case eventlog.Done:
		r.mark, r.tone, r.right = "✓", toneOK, fmtDur(e.End.Sub(e.Start))
	case eventlog.Waiting:
		r.mark, r.tone, r.label = "⏸", toneWait, e.Title+" · Needs your OK"
	case eventlog.Failed:
		r.mark, r.tone = "✗", toneFail
	default:
		r.mark, r.tone, r.label, r.right = "◐", toneRun, e.Title+"…", fmtDur(now.Sub(e.Start))
	}
	return r
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func fmtDur(d time.Duration) string {
	switch {
	case d < 0:
		return ""
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}
