package app

import (
	"strings"
	"testing"
)

func TestLogOpen(t *testing.T) {
	m := New("a.txt", "text", Options{})
	sized(m, 80, 10)
	press(m, ": n o p e enter")           // an error
	press(m, ": e c h o space h i enter") // a message
	press(m, "j j")                       // no message: nothing logged
	press(m, ": l o g - o p e n enter")
	got := m.b.ed.Text().String()
	if m.b.title != "[log] messages" || !strings.Contains(got, `error: no command "nope"`) || !strings.Contains(got, "  hi\n") {
		t.Fatalf("log %q (%s)", got, m.b.title)
	}
	if n := strings.Count(got, "\n"); n != 2 {
		t.Errorf("%d lines: %q", n, got)
	}
}
