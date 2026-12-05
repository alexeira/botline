package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/alexeira/botline/internal/eventlog"
)

var t0 = time.Date(2026, 12, 4, 21, 0, 0, 0, time.UTC)

func sec(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

func render(rows []trailRow) string {
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%d %s %s|%s|%s\n", r.depth, r.mark, r.bot, r.label, r.right)
	}
	return b.String()
}

func TestTrailShowsEachBotWithItsRunningSteps(t *testing.T) {
	m := newMentionModel(t)
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "test", At: sec(0)},
		{Kind: eventlog.Accepted, ID: "m1", At: sec(1)},
		{Kind: eventlog.Replied, ID: "m1", Bot: "grok", Text: "Passing it to @Reviewer\nand more", At: sec(17)},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Text: "read 3 files", Status: "running", At: sec(18)},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Status: "done", At: sec(20)},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: "p2", Text: "drafting", Status: "running", At: sec(21)},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "scout", Step: "p1", Text: "delete branch", Status: "waiting", At: sec(22)},
	})
	got := render(m.trail(st.Messages[0], false, sec(30)))
	want := "" +
		"0 ✓ |sent · accepted|1s\n" +
		"0 ✓ grok|Passing it to @Reviewer|17s\n" +
		"0 ◐ reviewer|drafting…|12s\n" +
		"1 ✓ |read 3 files|2s\n" +
		"1 ◐ |drafting…|9s\n" +
		"0 ⏸ scout|Needs your OK: delete branch|\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestTrailFoldsManySteps(t *testing.T) {
	m := newMentionModel(t)
	evs := []eventlog.Event{{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "x", At: sec(0)}}
	for i := 1; i <= 8; i++ {
		evs = append(evs, eventlog.Event{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: fmt.Sprint(i), Text: fmt.Sprint("step ", i), Status: "done", At: sec(i)})
	}
	evs = append(evs, eventlog.Event{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: "9", Text: "step 9", Status: "running", At: sec(9)})
	rows := m.trail(eventlog.Replay(evs).Messages[0], false, sec(10))
	var steps []string
	for _, r := range rows {
		if r.depth == 1 {
			steps = append(steps, r.label)
		}
	}
	if len(steps) != 6 || steps[0] != "+4 earlier" || steps[5] != "step 9…" {
		t.Fatalf("steps=%q, more than 6 fold to the last 5 with +N earlier", steps)
	}
}

func TestTrailFailedSend(t *testing.T) {
	m := newMentionModel(t)
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "x", At: sec(0)},
		{Kind: eventlog.Failure, ID: "m1", Error: "HTTP 401", At: sec(1)},
	})
	if got := render(m.trail(st.Messages[0], false, sec(2))); got != "0 ✗ |failed: HTTP 401|\n" {
		t.Fatalf("got %q", got)
	}
}

func TestFmtDur(t *testing.T) {
	for d, want := range map[time.Duration]string{40 * time.Millisecond: "40ms", 1500 * time.Millisecond: "1s", 75 * time.Second: "1m15s"} {
		if got := fmtDur(d); got != want {
			t.Errorf("fmtDur(%v)=%q want %q", d, got, want)
		}
	}
}

func TestTrailNewStatesAndShared(t *testing.T) {
	m := newMentionModel(t)
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "x", At: sec(0)},
		{Kind: eventlog.Accepted, ID: "m1", At: sec(1)},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Text: "review PR", Status: "queued", At: sec(2)},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "scout", Step: "p1", Text: "delete branch", Status: "declined", At: sec(3)},
		{Kind: eventlog.StepUpdate, ID: "m1", Bot: "neo", Step: "p1", Text: "migrate config", Status: "stopped", At: sec(4)},
		{Kind: eventlog.Shared, ID: "m1", Text: "block:claude", At: sec(5)},
	})
	got := render(m.trail(st.Messages[0], false, sec(6)))
	want := "" +
		"0 ✓ |sent · accepted|1s\n" +
		"0 ○ reviewer|queued: review PR|\n" +
		"0 – scout|declined: delete branch|\n" +
		"0 ■ neo|stopped: migrate config|\n" +
		"0 ↗ |sent to Claude|" + sec(5).Local().Format("15:04") + "\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestTrailThinkingAfterAcceptedUntilFirstAnswer(t *testing.T) {
	m := newMentionModel(t)
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "x", Note: "pass it to @Reviewer", At: sec(0)},
		{Kind: eventlog.Accepted, ID: "m1", At: sec(1)},
	})
	got := render(m.trail(st.Messages[0], false, sec(6)))
	want := "" +
		"0 ✓ |sent · accepted|1s\n" +
		"0 ◌ grok|thinking…|5s\n" +
		"0 ◌ reviewer|waiting…|\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	st = eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "x", Note: "pass it to @Reviewer", At: sec(0)},
		{Kind: eventlog.Accepted, ID: "m1", At: sec(1)},
		{Kind: eventlog.Replied, ID: "m1", Bot: "grok", Text: "passing it on", At: sec(9)},
		{Kind: eventlog.Replied, ID: "m1", Bot: "reviewer", Text: "done", At: sec(20)},
	})
	got = render(m.trail(st.Messages[0], false, sec(30)))
	if strings.Contains(got, "◌") {
		t.Fatalf("no thinking rows once everyone answered:\n%s", got)
	}
}

func TestTrailWaitingGivesUpAfterTenMinutes(t *testing.T) {
	m := newMentionModel(t)
	st := eventlog.Replay([]eventlog.Event{
		{Kind: eventlog.Sent, ID: "m1", Bot: "grok", Text: "x", Note: "@Reviewer", At: sec(0)},
		{Kind: eventlog.Accepted, ID: "m1", At: sec(1)},
		{Kind: eventlog.Replied, ID: "m1", Bot: "grok", Text: "passing it on", At: sec(9)},
	})
	got := render(m.trail(st.Messages[0], false, sec(11*60)))
	if !strings.Contains(got, "0 ○ reviewer|no reply|") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestBreathColorMovesBetweenFaintAndAccent(t *testing.T) {
	lo, hi := breathColor(0.0), breathColor(1.0)
	if lo != "#505050" || hi != "#FFC799" {
		t.Fatalf("lo=%s hi=%s", lo, hi)
	}
	if mid := breathColor(0.5); mid == lo || mid == hi {
		t.Fatalf("mid=%s must sit between", mid)
	}
}
