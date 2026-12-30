package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// space o lists the files used before, the latest first, without the one
// shown and those since deleted; choosing one opens it where it was left.
func TestRecentFilePicker(t *testing.T) {
	dir, state := t.TempDir(), t.TempDir()
	t.Chdir(dir)
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b, gone := write("a.txt", "one\ntwo\nthree\n"), write("b.txt", "b\n"), write("gone.txt", "x\n")

	// An earlier hang used gone.txt, then a.txt (left on line 3), then b.txt.
	m, _ := Open([]string{gone}, Options{StateDir: state})
	sized(m, 80, 20)
	press(m, ": "+keysOfText("open "+a)+" enter j j")
	press(m, ": "+keysOfText("open "+b)+" enter")
	if err := m.savePositions(); err != nil {
		t.Fatal(err)
	}
	m.Close()
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	m, _ = Open([]string{b}, Options{StateDir: state})
	sized(m, 80, 20)
	press(m, "space o")
	if m.picker == nil {
		t.Fatalf("no picker: %q", m.message)
	}
	labels := m.picker.Matches()
	if strings.Join(labels, " ") != "a.txt" {
		t.Errorf("recent files: %q", labels)
	}
	press(m, "enter")
	if m.b.path != a || m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text())) != 2 {
		t.Errorf("opened %q", m.b.path)
	}
	press(m, "space o")
	if it, ok := m.picker.Selected(); !ok || it.Label != "b.txt" {
		t.Errorf("after opening a.txt, b.txt is the most recent: %v", it)
	}
	press(m, "esc")

	// Files open now come in the order they were left.
	c := write("c.txt", "c\n")
	m, _ = Open([]string{c}, Options{StateDir: t.TempDir()})
	sized(m, 80, 20)
	for _, f := range []string{a, b, c} {
		press(m, ": "+keysOfText("open "+f)+" enter")
		time.Sleep(2 * time.Millisecond)
	}
	press(m, "space o")
	if got := strings.Join(m.picker.Matches(), " "); got != "b.txt a.txt" {
		t.Errorf("open files, at c.txt: %q", got)
	}
	press(m, "esc : "+keysOfText("open "+a)+" enter space o")
	if got := strings.Join(m.picker.Matches(), " "); got != "c.txt b.txt" {
		t.Errorf("open files, back at a.txt: %q", got)
	}
	press(m, "esc")

	none := sized(New("x", "", Options{}), 80, 20)
	press(none, "space o")
	if none.picker != nil || !strings.Contains(none.message, "no state folder") {
		t.Errorf("without a state folder: %q", none.message)
	}
}
