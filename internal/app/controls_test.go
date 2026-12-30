package app

import (
	"path/filepath"
	"strings"
	"testing"
)

// Control characters in a file are drawn as pictures, not sent to the
// terminal, where they could clear the screen or set the clipboard.
func TestControlCharactersAreShown(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "ok \x1b[2Jcleared \x07bell \u009b31m\x7f\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 5)
	view := m.View().Content
	for _, c := range []string{"\x1b[2J", "\x07", "\u009b", "\x7f"} {
		if strings.Contains(view, c) {
			t.Errorf("the view writes %q to the terminal", c)
		}
	}
	if got := strings.Split(frame(m), "\n")[0]; !strings.Contains(got, "␛[2Jcleared ␇bell �31m␡") {
		t.Errorf("first row %q", got)
	}
	// The cursor still moves one character at a time across them.
	d := drive(t, m)
	d.press("3 l")
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 3 {
		t.Errorf("cursor at %d, want on the escape at 3", r.From())
	}
	m.hover = "text \x1b]52;c;aGk=\x07"
	if view := m.View().Content; strings.Contains(view, "\x07") || strings.Contains(view, "\x1b]") {
		t.Errorf("the hover box writes controls: %q", view)
	}
}
