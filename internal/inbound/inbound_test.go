package inbound

import "testing"

func TestParseLine(t *testing.T) {
	r, ok, err := ParseLine(`@@bot {"id":"m1","bot":"g1","text":"hello"}`)
	if !ok || err != nil || r.ID != "m1" || r.Bot != "g1" || r.Text != "hello" {
		t.Fatalf("got %+v ok=%v err=%v", r, ok, err)
	}
	if _, ok, _ := ParseLine("hello @@bot {}"); ok {
		t.Fatal("prefix must be at the start of the line")
	}
	if _, ok, err := ParseLine(`@@bot {broken`); !ok || err == nil {
		t.Fatal("bad JSON after the prefix must be a reply with an error")
	}
	if _, ok, err := ParseLine(`@@bot {"bot":"g1","text":"x"}`); !ok || err == nil {
		t.Fatal("a reply without id must fail")
	}
	if _, ok, err := ParseLine("@@bot {\"id\":\"m1\",\"bot\":\"g1\",\"text\":\"x\"}\r"); !ok || err != nil {
		t.Fatal("a trailing carriage return must be ignored")
	}
	if _, ok, err := ParseLine(`@@bot {"id":"m1","text":"x"}`); !ok || err == nil {
		t.Fatal("a reply without bot must fail")
	}
	if _, ok, err := ParseLine(`@@bot {"id":"m1","bot":"g1","text":"  "}`); !ok || err == nil {
		t.Fatal("an empty reply must fail")
	}
}

func feed(m *Matcher, s string) (typed string, lines []string) {
	for _, r := range s {
		res := m.Key(string(r), false)
		typed += res.Release
	}
	res := m.Key("", true)
	typed += res.Release
	if res.Line != "" {
		lines = append(lines, res.Line)
	}
	return typed, lines
}

func TestMatcherCapturesInjectedLine(t *testing.T) {
	var m Matcher
	line := `@@bot {"id":"m1","text":"hello"}`
	typed, lines := feed(&m, line)
	if typed != "" || len(lines) != 1 || lines[0] != line {
		t.Fatalf("typed=%q lines=%q", typed, lines)
	}
}

func TestMatcherReleasesWhatITyped(t *testing.T) {
	var m Matcher
	var typed string
	for _, r := range "@@bx" {
		typed += m.Key(string(r), false).Release
	}
	if typed != "@@bx" {
		t.Fatalf("typed=%q, want @@bx", typed)
	}
	res := m.Key("", true)
	if res.Line != "" || !res.PassEnter {
		t.Fatalf("enter outside a capture must pass through: %+v", res)
	}
}

func TestMatcherHoldsPrefixUntilFlush(t *testing.T) {
	var m Matcher
	if r := m.Key("@", false); r.Release != "" || !m.Holding() {
		t.Fatalf("a lone @ must be held: %+v", r)
	}
	if got := m.Flush(); got != "@" {
		t.Fatalf("flush=%q, want @", got)
	}
	if m.Holding() {
		t.Fatal("flush must empty the buffer")
	}
}

func TestMatcherAcceptsMultiRuneKeys(t *testing.T) {
	var m Matcher
	m.Key(`@@bot {"id":`, false)
	m.Key(`"m1"}`, false)
	if res := m.Key("", true); res.Line != `@@bot {"id":"m1"}` {
		t.Fatalf("line=%q", res.Line)
	}
}

func TestSplitPaste(t *testing.T) {
	replies, rest := SplitPaste("@@bot {\"id\":\"a\",\"bot\":\"g1\",\"text\":\"1\"}\nmy text\n@@bot {\"id\":\"b\",\"bot\":\"g1\",\"text\":\"2\"}\n")
	if len(replies) != 2 || replies[0].ID != "a" || replies[1].ID != "b" {
		t.Fatalf("replies=%+v", replies)
	}
	if rest != "my text" {
		t.Fatalf("rest=%q", rest)
	}
}

func TestParseStepLine(t *testing.T) {
	r, ok, err := ParseLine(`@@bot {"id":"m1","bot":"reviewer","step":"p1","title":"searching the repo","status":"running"}`)
	if !ok || err != nil || r.Step != "p1" || r.Title != "searching the repo" || r.Status != "running" || r.Bot != "reviewer" {
		t.Fatalf("r=%+v ok=%v err=%v", r, ok, err)
	}
	if !r.IsStep() {
		t.Fatal("a line with step is a step")
	}
	if _, _, err := ParseLine(`@@bot {"id":"m1","bot":"reviewer","step":"p1","status":"dancing"}`); err == nil {
		t.Fatal("unknown status must fail")
	}
	if _, _, err := ParseLine(`@@bot {"id":"m1","step":"p1","status":"done"}`); err == nil {
		t.Fatal("a step needs its bot")
	}
}

func TestParseNewStepStates(t *testing.T) {
	for _, e := range []string{"queued", "declined", "stopped"} {
		if _, _, err := ParseLine(`@@bot {"id":"m1","bot":"reviewer","step":"p1","status":"` + e + `"}`); err != nil {
			t.Errorf("%s: %v", e, err)
		}
	}
}

func TestParseReplyID(t *testing.T) {
	r, ok, err := ParseLine(`@@bot {"id":"m1","bot":"g1","text":"hello","reply_id":"r1"}`)
	if !ok || err != nil || r.ReplyID != "r1" {
		t.Fatalf("r=%+v ok=%v err=%v", r, ok, err)
	}
}
