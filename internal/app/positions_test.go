package app

import (
	"slices"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func cursorLineCol(m *Model) (int, int) {
	t := m.b.ed.Text()
	pos := m.b.ed.Selection().PrimaryRange().Cursor(t)
	line := t.ByteToLine(pos)
	return line, pos - t.LineStart(line)
}

func TestReopeningAFileReturnsToTheCursor(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	dir := writeFiles(t, map[string]string{"a.txt": sb.String(), "b.txt": "one\ntwo\nthree\n"})
	state := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")

	m, err := Open([]string{a}, Options{StateDir: state})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 20)
	press(m, "7 0 g g l l l") // line 70 (0-based 69), column 3
	m.Close()

	m, _ = Open([]string{a}, Options{StateDir: state})
	if l, c := cursorLineCol(m); l != 69 || c != 3 {
		t.Fatalf("the cursor is at %d:%d, want 69:3", l, c)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if f := frame(m); !strings.Contains(f, "line 68") || !strings.Contains(f, "line 70") {
		t.Errorf("the window does not show the cursor (top %d, height %d):\n%q", m.win.top, m.textHeight(), frame(m))
	}

	// Closing a buffer remembers too; a line past the end is ignored.
	press(m, "g g")
	cmdline(m, "open "+b)
	press(m, "j")
	cmdline(m, "buffer-close")
	m.Close()
	m, _ = Open([]string{a, b}, Options{StateDir: state})
	if l, _ := cursorLineCol(m); l != 0 {
		t.Errorf("a.txt: the cursor is on line %d, want 0", l)
	}
	m.showOnly(m.bufs[1])
	if l, _ := cursorLineCol(m); l != 1 {
		t.Errorf("b.txt: the cursor is on line %d, want 1", l)
	}
	m.Close()

	// Without a state folder nothing is remembered.
	m, _ = Open([]string{a}, Options{})
	press(m, "5 0 g g")
	m.Close()
	m, _ = Open([]string{a}, Options{StateDir: t.TempDir()})
	if l, _ := cursorLineCol(m); l != 0 {
		t.Errorf("a fresh state folder put the cursor on line %d", l)
	}
}

func TestFileLineArgumentWinsOverTheRememberedPosition(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	dir := writeFiles(t, map[string]string{"a.txt": sb.String()})
	state := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	m, _ := Open([]string{a}, Options{StateDir: state})
	press(m, "4 0 g g")
	m.Close()
	m, _ = Open([]string{a + ":10"}, Options{StateDir: state})
	if l, _ := cursorLineCol(m); l != 9 {
		t.Errorf("the cursor is on line %d, want 9", l)
	}
}

func TestOpeningFileLineAndColumn(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree four\n", "odd:2": "a file with a colon\n"})
	a := filepath.Join(dir, "a.txt")
	for _, c := range []struct {
		arg        string
		line, col  int
		wantBuffer string
	}{
		{a + ":3:7", 2, 6, "a.txt"},
		{a + ":2:", 1, 0, "a.txt"},
		{a + ":99", 3, 0, "a.txt"}, // past the end: the last line
		{filepath.Join(dir, "odd:2"), 0, 0, "odd:2"},
	} {
		m, err := Open([]string{c.arg}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := filepath.Base(m.b.path); got != c.wantBuffer {
			t.Errorf("%s opened %s, want %s", c.arg, got, c.wantBuffer)
		}
		if l, col := cursorLineCol(m); l != c.line || col != c.col {
			t.Errorf("%s: cursor at %d:%d, want %d:%d", c.arg, l, col, c.line, c.col)
		}
	}
}

func TestBreakpointsAreRemembered(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.prog": "one\ntwo\nthree\n"})
	state := t.TempDir()
	a := filepath.Join(dir, "a.prog")
	m, err := Open([]string{a}, Options{StateDir: state})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 8)
	press(m, "space G b j")
	cmdline(m, "debug-condition n > 2")
	m.Close()

	m, _ = Open([]string{a}, Options{StateDir: state})
	want := []editor.Breakpoint{{Line: 0}, {Line: 1, Condition: "n > 2"}}
	if got := m.b.ed.BreakpointList(); !slices.Equal(got, want) {
		t.Errorf("reopened with %v, want %v", got, want)
	}
	// Removing them is remembered too.
	press(m, "g g space G b j space G b")
	m.Close()
	m, _ = Open([]string{a}, Options{StateDir: state})
	if m.b.ed.HasBreakpoints() {
		t.Errorf("removed breakpoints came back: %v", m.b.ed.BreakpointList())
	}
	m.Close()
}
