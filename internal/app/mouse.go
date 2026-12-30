package app

import (
	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// wheelLines is how far a turn of the mouse wheel scrolls, as Helix's
// default scroll_lines.
const wheelLines = 3

// drag is a selection being made with the mouse.
type drag struct {
	win    *window
	anchor int
}

// windowAt is the window whose area (status line included) holds the
// screen cell, or nil.
func (m *Model) windowAt(x, y int) *window {
	for _, w := range m.windows() {
		if x >= w.x && x < w.x+w.w && y >= w.y && y < w.y+w.h {
			return w
		}
	}
	return nil
}

// posAt is the text position drawn at a screen cell of w's text area, as
// Helix's pos_at_screen_coords: past a line's end it is the line's last
// grapheme, below the text it is the end of the text, and over the gutter
// it is the line's first one. Rows outside the text area are clamped.
func (m *Model) posAt(w *window, x, y int) int {
	t := w.b.ed.Text()
	row := min(max(y-w.y, 0), max(w.h-2, 0))
	v, moved := m.step(w, w.topV(), row)
	if moved < row {
		return t.Len()
	}
	col := max(x-w.x-gutterWidth(w.b), 0)
	wrap := m.wrapWidth(w)
	if wrap == 0 { // one row, its hints included, scrolled by left
		return m.lineLayout(w, v.line, 1<<30).PosAt(0, col+w.left)
	}
	return m.lineLayout(w, v.line, wrap).PosAt(v.row, col)
}

// mouse handles clicks, drags and the wheel, when the mouse option is on.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	if !m.mouseOn {
		return nil
	}
	ev := msg.Mouse()
	if m.picker == nil && m.terminalMouse(msg) {
		return nil
	}
	if m.picker == nil && m.treeMouse(msg) {
		return nil
	}
	if m.picker != nil { // the wheel moves through a picker's items
		if _, ok := msg.(tea.MouseWheelMsg); ok {
			switch ev.Button {
			case tea.MouseWheelUp:
				return m.pickerKey("up")
			case tea.MouseWheelDown:
				return m.pickerKey("down")
			}
		}
		return nil
	}
	switch msg.(type) {
	case tea.MouseClickMsg:
		if ev.Y < m.top() {
			if ev.Button == tea.MouseLeft {
				m.bufferlineClick(ev.X)
			}
			return nil
		}
		w := m.windowAt(ev.X, ev.Y)
		if w == nil || ev.Button != tea.MouseLeft {
			return nil
		}
		if w != m.win {
			m.focus(w)
		}
		if ev.Y >= w.y+w.h-1 { // the status line focuses only
			return nil
		}
		ed := w.b.ed
		t := ed.Text()
		if line, ok := m.foldMarkerAt(w, ev.X, ev.Y); ok { // ⋯ N lines opens the fold
			ed.Unfold(line)
			m.drag = nil
			return nil
		}
		pos := m.posAt(w, ev.X, ev.Y)
		if ev.Mod.Contains(tea.ModAlt) { // another cursor, as Helix's alt-click
			sel := ed.Selection()
			ranges := append(append([]text.Range{}, sel.Ranges...), text.Point(pos))
			ed.SetSelection(text.Selection{Ranges: ranges, Primary: len(ranges) - 1}.Normalize().EnsureInvariants(t))
			m.drag = nil
		} else {
			ed.PushJump()
			ed.SetSelection(text.Single(pos, pos).EnsureInvariants(t))
			m.drag = &drag{w, pos}
		}
		m.scroll()
	case tea.MouseMotionMsg:
		if m.drag == nil || ev.Button != tea.MouseLeft {
			return nil
		}
		w := m.drag.win
		if w != m.win || w.b != m.b {
			m.drag = nil
			return nil
		}
		ed := w.b.ed
		t := ed.Text()
		pos := m.posAt(w, ev.X, ev.Y)
		r := text.Point(min(m.drag.anchor, t.Len())).PutCursor(t, pos, true)
		ed.SetSelection(text.Selection{Ranges: []text.Range{r}}.EnsureInvariants(t))
		m.scroll()
	case tea.MouseReleaseMsg:
		m.drag = nil
	case tea.MouseWheelMsg:
		w := m.windowAt(ev.X, ev.Y)
		if w == nil {
			return nil
		}
		n := 0
		switch ev.Button {
		case tea.MouseWheelUp:
			n = -wheelLines
		case tea.MouseWheelDown:
			n = wheelLines
		default:
			return nil
		}
		if t := w.b.term; t != nil { // back through its history
			if !t.emu.IsAltScreen() {
				t.scroll(-n)
			}
			return nil
		}
		// The window under the pointer scrolls; the focus stays.
		focused := m.win
		if w != focused {
			m.focus(w)
			defer m.focus(focused)
		}
		m.scrollBy(n, false)
	}
	return nil
}

// foldMarkerAt reports whether a click at x, y is on a fold's "⋯ N
// lines" marker, past the end of its header line, and that line.
func (m *Model) foldMarkerAt(w *window, x, y int) (int, bool) {
	row := min(max(y-w.y, 0), max(w.h-2, 0))
	v, moved := m.step(w, w.topV(), row)
	if moved < row {
		return 0, false
	}
	if _, ok := w.b.ed.FoldAfter(v.line); !ok {
		return 0, false
	}
	wrap := m.wrapWidth(w)
	col := x - w.x - gutterWidth(w.b)
	if wrap == 0 {
		col += w.left
	}
	layout := m.lineLayout(w, v.line, max(wrap, 0))
	if wrap == 0 {
		layout = m.lineLayout(w, v.line, 1<<30)
	}
	last, end := layout.Rows()-1, 0
	for _, g := range layout.Glyphs {
		if g.Row == last {
			end = max(end, g.Col+g.Width)
		}
	}
	return v.line, v.row == last && col >= end
}
