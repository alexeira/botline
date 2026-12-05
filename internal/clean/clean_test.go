package clean

import (
	"strings"
	"testing"
)

func TestTextDropsEscapesAndKeepsText(t *testing.T) {
	in := "hello\x1b]8;;http://evil\x07click\x1b]8;;\x07 \x1b[5;31mRED\x9b2J\r\nhéllo\twörld\x08"
	got := Text(in)
	if strings.ContainsAny(got, "\x1b\x07\x08\r\u009b") {
		t.Fatalf("control bytes left: %q", got)
	}
	if strings.Contains(got, "evil") || strings.Contains(got, "[5;31m") {
		t.Fatalf("sequence parameters left as text: %q", got)
	}
	if !strings.Contains(got, "helloclick") || !strings.Contains(got, "héllo\twörld") || !strings.Contains(got, "RED") {
		t.Fatalf("text lost: %q", got)
	}
}

func TestLineIsOneLine(t *testing.T) {
	if got := Line(" a\nb\tc \x1b[0m"); got != "a b c" {
		t.Fatalf("got %q", got)
	}
}
