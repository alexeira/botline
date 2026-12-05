package clipwatch

import (
	"bufio"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		line string
		text string
		ok   bool
	}{
		{`{"text":"hello","concealed":false}`, "hello", true},
		{`{"text":null,"concealed":true}`, "", false},
		{`{"text":"secret","concealed":true}`, "", false},
		{`{"text":null,"concealed":false}`, "", false},
		{`{"text":"   ","concealed":false}`, "", false},
		{`broken`, "", false},
	}
	for _, c := range cases {
		text, ok := Parse([]byte(c.line))
		if text != c.text || ok != c.ok {
			t.Errorf("Parse(%s) = %q %v, want %q %v", c.line, text, ok, c.text, c.ok)
		}
	}
}

func TestReadLineSkipsOversizeLinesAndKeepsGoing(t *testing.T) {
	big := strings.Repeat("x", 300)
	r := bufio.NewReaderSize(strings.NewReader("a\n"+big+"\nb\n"), 16)
	var got []string
	for {
		line, err := readLine(r, 100)
		if line != nil {
			got = append(got, strings.TrimSuffix(string(line), "\n"))
		}
		if err != nil {
			break
		}
	}
	if strings.Join(got, ",") != "a,b" {
		t.Fatalf("got %q", got)
	}
}

type fakeClip struct {
	types []string
	text  string
	err   error
}

func (f *fakeClip) poller() *poller {
	return &poller{src: source{
		types: func(context.Context) ([]string, error) { return f.types, nil },
		text:  func(context.Context) (string, error) { return f.text, f.err },
	}}
}

func TestPollerEmitsOnlyNewCopies(t *testing.T) {
	f := &fakeClip{text: "already here"}
	p := f.poller()
	ctx := context.Background()
	step := func() (string, bool) { return p.step(ctx) }

	if _, ok := step(); ok {
		t.Fatal("the content present at start must not be sent")
	}
	if _, ok := step(); ok {
		t.Fatal("unchanged clipboard must not be sent")
	}
	f.text = "line one\nline two\n"
	if got, ok := step(); !ok || got != "line one\nline two\n" {
		t.Fatalf("got %q %v", got, ok)
	}
	if _, ok := step(); ok {
		t.Fatal("same copy twice")
	}
	f.text = "   "
	if _, ok := step(); ok {
		t.Fatal("blank copy must be skipped")
	}
	f.text, f.err = "", errors.New("Nothing is copied")
	if _, ok := step(); ok {
		t.Fatal("empty clipboard must be skipped")
	}
	f.text, f.err = "again", nil
	if got, ok := step(); !ok || got != "again" {
		t.Fatalf("got %q %v", got, ok)
	}
}

func TestPollerSkipsConcealedCopies(t *testing.T) {
	f := &fakeClip{text: "base"}
	p := f.poller()
	ctx := context.Background()
	p.step(ctx)
	f.types, f.text = []string{"text/plain", "x-kde-passwordManagerHint"}, "hunter2"
	if got, ok := p.step(ctx); ok {
		t.Fatalf("concealed copy sent: %q", got)
	}
	f.types = []string{"text/plain"}
	if got, ok := p.step(ctx); !ok || got != "hunter2" {
		t.Fatalf("the same text copied normally must be sent, got %q %v", got, ok)
	}
}

func TestPollerSkipsHugeCopyAndKeepsWatching(t *testing.T) {
	f := &fakeClip{text: "base", err: nil}
	p := f.poller()
	ctx := context.Background()
	p.step(ctx)
	f.text, f.err = "", errTooBig
	if _, ok := p.step(ctx); ok {
		t.Fatal("huge copy sent")
	}
	if _, ok := p.step(ctx); ok {
		t.Fatal("huge copy sent on repeat")
	}
	f.text, f.err = "small", nil
	if got, ok := p.step(ctx); !ok || got != "small" {
		t.Fatalf("got %q %v", got, ok)
	}
}

func TestPickBackend(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	tools := func(names ...string) func(string) bool {
		return func(n string) bool { return slices.Contains(names, n) }
	}
	cases := []struct {
		env   map[string]string
		tools []string
		want  string
		fail  string
	}{
		{map[string]string{"WAYLAND_DISPLAY": "w", "DISPLAY": ":0"}, []string{"wl-paste", "xclip"}, "wl-paste", ""},
		{map[string]string{"WAYLAND_DISPLAY": "w", "DISPLAY": ":0"}, []string{"xclip"}, "xclip", ""},
		{map[string]string{"DISPLAY": ":0"}, []string{"xsel"}, "xsel", ""},
		{map[string]string{"WAYLAND_DISPLAY": "w"}, nil, "", "wl-clipboard"},
		{map[string]string{"DISPLAY": ":0"}, []string{"wl-paste"}, "", "xclip"},
		{nil, []string{"xclip"}, "", "no graphical session"},
	}
	for i, c := range cases {
		got, err := pickBackend(env(c.env), tools(c.tools...))
		if got != c.want || (c.fail == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.fail)) {
			t.Errorf("case %d: got %q, %v", i, got, err)
		}
	}
}

func TestPollerSkipsACopyMarkedConcealedAfterTheTextWasRead(t *testing.T) {
	calls := 0
	p := &poller{src: source{
		types: func(context.Context) ([]string, error) {
			calls++
			if calls >= 4 {
				return []string{"text/plain", concealedType}, nil
			}
			return []string{"text/plain"}, nil
		},
		text: func(context.Context) (string, error) { return "hunter2", nil },
	}}
	ctx := context.Background()
	p.step(ctx) // baseline: types call 1, then types call 2 after the read
	if got, ok := p.step(ctx); ok {
		t.Fatalf("got %q", got)
	}
	p.step(ctx) // types calls 3 and 4: the hint appears after the read
	if _, ok := p.step(ctx); ok {
		t.Fatal("concealed copy sent")
	}
}
