package ui

import "testing"

func TestClampLines(t *testing.T) {
	long := "one two three four five six seven eight nine ten eleven twelve"
	if got := clampLines(long, 10, 2); got != "one two\nthree four…" {
		t.Fatalf("got %q", got)
	}
	if got := clampLines("line\n\n\n  with   indent\n", 40, 5); got != "line\n\nwith indent" {
		t.Fatalf("line breaks stay, blank runs and spaces collapse, got %q", got)
	}
	if got := clampLines("one\ntwo\nthree\nfour", 40, 2); got != "one\ntwo…" {
		t.Fatalf("got %q", got)
	}
	if got := clampLines("short", 40, 3); got != "short" {
		t.Fatalf("got %q", got)
	}
}
