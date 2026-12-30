package app

import (
	"github.com/hang-editor/hang/internal/text"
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

// A file name or a message with control characters does not reach the
// terminal through the status line, the bufferline or a picker either.
func TestControlCharactersInNames(t *testing.T) {
	dir := writeFiles(t, map[string]string{"evil\x1b]0;T\x07.txt": "x\n", "b.txt": "y\n"})
	m, err := Open([]string{filepath.Join(dir, "evil\x1b]0;T\x07.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 12)
	check := func(what string) {
		v := m.View().Content
		if strings.Contains(v, "\x07") || strings.Contains(v, "\x1b]0") {
			t.Errorf("%s leaks", what)
		}
	}
	m.bufferline = "always"
	check("status line / bufferline")
	m.message = "said \x1b]0;T\x07"
	check("message")
	m.message = ""
	d := drive(t, m)
	d.press("space f")
	d.until("picker", func() bool { return m.picker != nil && m.picker.Len() >= 2 })
	check("file picker")
	d.press("esc space b")
	check("buffer picker")
}

// A preview of a file with control characters and completion labels with
// them do not write them to the terminal.
func TestControlCharactersInPreviewsAndMenus(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "x\n", "evil.txt": "clear \x1b[2J here\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 120, 20)
	d.press("space f " + keysOfText("evil"))
	d.until("the preview", func() bool { return strings.Contains(frame(m), "clear ␛[2J here") })
	if strings.Contains(m.View().Content, "\x1b[2J") {
		t.Error("the preview writes the escape")
	}
	if got := truncate(text.VisibleControls("a\x1b]0;T\x07b"), 20); strings.ContainsAny(got, "\x1b\x07") {
		t.Errorf("completion label %q", got)
	}
}
