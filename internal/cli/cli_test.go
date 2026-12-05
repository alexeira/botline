package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/store"
)

func seeded(t *testing.T) (string, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := s.Append("p-1", eventlog.Event{Kind: eventlog.Sent, ID: "m1", Bot: "grok", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	return dir, s
}

func run(stdin string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func last(t *testing.T, s *store.Store) eventlog.Event {
	t.Helper()
	evs, _, err := s.Since("p-1", 0)
	if err != nil || len(evs) == 0 {
		t.Fatalf("evs=%v err=%v", evs, err)
	}
	return evs[len(evs)-1].Event
}

func TestReplyWritesAnAnswerToTheMessagesPanel(t *testing.T) {
	dir, s := seeded(t)
	code, _, stderr := run("", "reply", "--state", dir, "--id", "m1", "--bot", "scout", "--text", "done here")
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	ev := last(t, s)
	if ev.Kind != eventlog.Replied || ev.Bot != "scout" || ev.Text != "done here" || ev.At.IsZero() {
		t.Fatalf("ev=%+v", ev)
	}
}

func TestReplyReadsTheTextFromStdin(t *testing.T) {
	dir, s := seeded(t)
	if code, _, stderr := run("line one\nline two\n", "reply", "--state", dir, "--id", "m1", "--bot", "scout"); code != 0 {
		t.Fatalf("stderr=%s", stderr)
	}
	if ev := last(t, s); ev.Text != "line one\nline two" {
		t.Fatalf("text=%q", ev.Text)
	}
}

func TestStepMapsEnglishStatus(t *testing.T) {
	dir, s := seeded(t)
	code, _, stderr := run("", "step", "--state", dir, "--id", "m1", "--bot", "scout", "--step", "p1", "--title", "searching the repo", "--status", "waiting")
	if code != 0 {
		t.Fatalf("stderr=%s", stderr)
	}
	ev := last(t, s)
	if ev.Kind != eventlog.StepUpdate || ev.Step != "p1" || ev.Text != "searching the repo" || ev.Status != string(eventlog.Waiting) {
		t.Fatalf("ev=%+v", ev)
	}
}

func TestErrorsAreInEnglishAndWriteNothing(t *testing.T) {
	dir, s := seeded(t)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"reply", "--state", dir, "--id", "nope", "--bot", "scout", "--text", "x"}, "unknown message id"},
		{[]string{"reply", "--state", dir, "--id", "m1", "--text", "x"}, "--bot is required"},
		{[]string{"reply", "--state", dir, "--id", "m1", "--bot", "scout", "--text", " "}, "empty"},
		{[]string{"step", "--state", dir, "--id", "m1", "--bot", "scout", "--step", "p1", "--status", "dancing"}, "running, done, waiting, failed, queued, declined, stopped"},
		{[]string{"fly"}, "unknown command"},
	}
	for _, c := range cases {
		code, _, stderr := run("", c.args...)
		if code == 0 || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: code=%d stderr=%q, want %q", c.args, code, stderr, c.want)
		}
	}
	evs, _, _ := s.Since("p-1", 0)
	if len(evs) != 1 {
		t.Fatalf("a failed command must write nothing, events=%d", len(evs))
	}
}
