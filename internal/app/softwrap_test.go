package app

import (
	"strings"
	"testing"
)

func TestSoftWrap(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("alpha beta gamma ", 6)) + "\n"
	m := sized(New("a.txt", "    "+long+"short\n", Options{}), 30, 12)
	cmdline(m, "set soft-wrap.enable true")
	got := frame(m)
	for _, want := range []string{"1 ", "↪ ", "short"} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
	// No row is wider than the window.
	for _, l := range strings.Split(got, "\n") {
		if w := len([]rune(l)); w > 30 {
			t.Errorf("row of %d columns: %q", w, l)
		}
	}
	// Continued rows keep the indent: the indicator follows four spaces.
	if !strings.Contains(got, "    ↪ ") {
		t.Errorf("indent not kept:\n%s", got)
	}
	// j moves by rows: from the first row to the second, same line.
	press(m, "j")
	if line := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text())); line != 0 {
		t.Errorf("j left the wrapped line: %d", line)
	}
	press(m, "g j")
	if line := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text())); line != 1 {
		t.Errorf("g j moves by lines: %d", line)
	}
	cmdline(m, "toggle soft-wrap.enable")
	if strings.Contains(frame(m), "↪") {
		t.Error("soft wrap still shown after toggling it off")
	}
}

func TestSoftWrapScrollsByRows(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 60)) + "\n"
	m := sized(New("a.txt", long+long+long+"end\n", Options{}), 30, 8)
	cmdline(m, "set soft-wrap.enable true")
	for i := 0; i < 20; i++ {
		press(m, "j")
		if _, cur := m.renderText(m.win); cur == nil {
			t.Fatalf("cursor off screen after %d j: top %d row %d\n%s", i+1, m.win.top, m.win.topRow, frame(m))
		}
	}
	if m.win.top == 0 && m.win.topRow == 0 {
		t.Error("the window never scrolled")
	}
	press(m, "g g")
	if m.win.top != 0 || m.win.topRow != 0 {
		t.Errorf("g g: top %d row %d", m.win.top, m.win.topRow)
	}
}
