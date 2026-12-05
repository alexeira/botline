package handoff

import (
	"strings"
	"testing"
)

func TestCleanDropsControlSequencesSoAPasteCannotSubmit(t *testing.T) {
	in := "hello\x1b[201~\rrm -rf\x07 end\r\nhéllo\twörld\x1b]52;c;AAAA\x07"
	got := Clean(in)
	if strings.ContainsAny(got, "\x1b\r\x07") {
		t.Fatalf("control bytes left: %q", got)
	}
	if !strings.Contains(got, "hello") || !strings.Contains(got, "héllo\twörld") || !strings.Contains(got, "end\nhéllo") {
		t.Fatalf("text lost: %q", got)
	}
}

func TestPasteWrapsCleanTextWithoutEnter(t *testing.T) {
	p := Paste("one\r\ntwo\x1b[201~")
	if !strings.HasPrefix(p, "\x1b[200~") || !strings.HasSuffix(p, "\x1b[201~") {
		t.Fatalf("not a bracketed paste: %q", p)
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(p, "\x1b[200~"), "\x1b[201~")
	if strings.ContainsAny(inner, "\x1b\r") || strings.HasSuffix(p, "\r") {
		t.Fatalf("paste can end early or submit: %q", p)
	}
}

func TestSendPastesThenPressesEnterOnce(t *testing.T) {
	var calls [][]string
	run := func(args ...string) error { calls = append(calls, args); return nil }
	if err := Send(run, nil, "block:abc", "hello\r\nworld"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("calls=%q, want the paste and then Enter", calls)
	}
	paste, enter := calls[0], calls[1]
	if len(paste) != 4 || paste[0] != "send" || paste[2] != "block:abc" || paste[3] != Paste("hello\r\nworld") {
		t.Fatalf("paste=%q", paste)
	}
	if len(enter) != 4 || enter[2] != "block:abc" || enter[3] != "\r" {
		t.Fatalf("enter=%q", enter)
	}
	if err := Send(run, nil, "", "hello"); err == nil {
		t.Fatal("no block, no send")
	}
}

func TestSendRefusesABlockThatIsNotClaude(t *testing.T) {
	var calls int
	run := func(args ...string) error { calls++; return nil }
	shell := func(string) (string, error) { return "", nil }
	if err := Send(run, shell, "block:abc", "rm -rf ~"); err == nil || !strings.Contains(err.Error(), "no agent") {
		t.Fatalf("err=%v, want a refusal for a block with no agent", err)
	}
	if err := Send(run, nil, "block:abc", strings.Repeat("a", MaxText+1)); err == nil {
		t.Fatal("an oversize thread must be refused")
	}
	if calls != 0 {
		t.Fatalf("rex was called %d times", calls)
	}
	pi := func(string) (string, error) { return "pi", nil }
	if err := Send(run, pi, "block:abc", "hello"); err != nil || calls != 2 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestAgentReadsProgramStatus(t *testing.T) {
	cases := map[string]string{
		`{"records":[{"state":"working","app":"claude-code","effective_app":"claude-code"}]}`: "claude-code",
		`{"records":[{"id":"sub/1","effective_app":"x"},{"id":"","effective_app":"grok"}]}`:   "grok",
		`{"records":[]}`: "",
		`{}`:             "",
	}
	for in, want := range cases {
		if got, err := agent([]byte(in)); err != nil || got != want {
			t.Fatalf("%s: got %q err=%v", in, got, err)
		}
	}
}
