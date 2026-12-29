package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func click(m *Model, x, y int, mod tea.KeyMod) {
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod})
}

func TestMouse(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("first line\n\tsecond\nthird\n")
	for i := 0; i < 40; i++ {
		sb.WriteString("filler\n")
	}
	m := sized(New("a.txt", sb.String(), Options{}), 40, 10)
	gw := gutterWidth(m.b)
	head := func() int { return m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()) }

	if v := m.View(); v.MouseMode != tea.MouseModeCellMotion {
		t.Errorf("mouse mode %v", v.MouseMode)
	}

	// A click puts the cursor where it is drawn; the tab is 4 columns.
	click(m, gw+6, 0, 0)
	if head() != 6 {
		t.Errorf("clicked on 'l' of line: %d", head())
	}
	click(m, gw+4, 1, 0)
	if head() != 12 {
		t.Errorf("clicked on 's' after the tab: %d", head())
	}
	click(m, gw+30, 2, 0) // past the end: the line's last grapheme (the newline)
	if head() != 24 {
		t.Errorf("past the end: %d", head())
	}

	// Dragging selects from where the button went down.
	click(m, gw+0, 0, 0)
	m.Update(tea.MouseMotionMsg{X: gw + 4, Y: 2, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: gw + 4, Y: 2, Button: tea.MouseLeft})
	r := m.b.ed.Selection().PrimaryRange()
	if r.From() != 0 || r.To() != 24 {
		t.Errorf("dragged %+v, want 0..24 (third included)", r)
	}
	m.Update(tea.MouseMotionMsg{X: gw, Y: 3, Button: tea.MouseLeft})
	if m.b.ed.Selection().PrimaryRange().To() != 24 {
		t.Error("motion after the release still selects")
	}

	// Alt-click adds a cursor and makes it primary.
	click(m, gw+1, 0, 0)
	click(m, gw+2, 2, tea.ModAlt)
	if sel := m.b.ed.Selection(); sel.Len() != 2 || head() != 21 {
		t.Errorf("alt-click: %d ranges, head %d", sel.Len(), head())
	}

	// The wheel scrolls; the cursor stays in view.
	m.Update(tea.MouseWheelMsg{X: gw, Y: 3, Button: tea.MouseWheelDown})
	m.Update(tea.MouseWheelMsg{X: gw, Y: 3, Button: tea.MouseWheelDown})
	if m.win.top != 6 {
		t.Errorf("top %d after two turns", m.win.top)
	}
	if l := m.b.ed.Text().ByteToLine(head()); l < m.win.top {
		t.Errorf("the cursor (line %d) was left above the view", l)
	}
	// Clicking below the text goes to its end.
	m.Update(tea.MouseWheelMsg{X: gw, Y: 3, Button: tea.MouseWheelDown})
	for range 20 {
		m.Update(tea.MouseWheelMsg{X: gw, Y: 3, Button: tea.MouseWheelDown})
	}
	click(m, gw, 8, 0)
	if head() != m.b.ed.Text().Len() && m.b.ed.Text().ByteToLine(head()) != m.b.ed.Text().LenLines()-1 {
		t.Errorf("below the text: %d of %d", head(), m.b.ed.Text().Len())
	}

	// :set mouse false gives the terminal its selection back.
	cmdline(m, "set mouse false")
	if v := m.View(); v.MouseMode != tea.MouseModeNone {
		t.Error("the mouse is still captured")
	}
	before := head()
	click(m, gw, 0, 0)
	if head() != before {
		t.Error("a click moved the cursor with the mouse off")
	}
}

func TestMouseSplitsAndWrap(t *testing.T) {
	m := sized(New("a.txt", "one two three four five six seven\nnext\n", Options{}), 40, 10)
	press(m, "ctrl+w v")
	if len(m.windows()) != 2 {
		t.Fatal("no split")
	}
	m.View() // lays the windows out
	left, right := m.windows()[0], m.windows()[1]
	if m.win != right && m.win != left {
		t.Fatal("no focus")
	}
	other := left
	if m.win == left {
		other = right
	}
	click(m, other.x+gutterWidth(other.b)+4, other.y, 0)
	if m.win != other || m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()) != 4 {
		t.Errorf("the click focuses the other window at 'two'")
	}

	// With soft wrap, a click on a continuation row finds the text there.
	press(m, "ctrl+w o")
	cmdline(m, "set soft-wrap.enable true")
	sized(m, 20, 10)
	m.View()
	w := m.win
	gw := gutterWidth(w.b)
	lay := m.lineLayout(w, 0, m.wrapWidth(w))
	if lay.Rows() < 2 {
		t.Fatalf("the line does not wrap at %d", m.wrapWidth(w))
	}
	want := lay.PosAt(1, lay.RowStart(1)) // "four", the second row's first word
	if want != 14 {
		t.Fatalf("the second row starts at %d, want 14 (four)", want)
	}
	click(m, gw+lay.RowStart(1), 1, 0)
	if got := m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()); got != want {
		t.Errorf("second row starts at %d, clicked %d", want, got)
	}
}
