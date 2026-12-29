package app

import (
	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// scrollMargin is how many lines stay visible above and below the cursor
// (Helix's scrolloff), less in small windows.
const scrollMargin = 3

func (m *Model) margin(h int) int { return min(scrollMargin, (h-1)/2) }

// scrollView runs a view command, as Helix's commands of the same names.
func (m *Model) scrollView(name string, count int) {
	h := m.textHeight()
	switch name {
	case "page_up":
		m.scrollBy(-h, false)
	case "page_down":
		m.scrollBy(h, false)
	case "half_page_up":
		m.scrollBy(-h/2, false)
	case "half_page_down":
		m.scrollBy(h/2, false)
	case "page_cursor_up":
		m.scrollBy(-h, true)
	case "page_cursor_down":
		m.scrollBy(h, true)
	case "page_cursor_half_up":
		m.scrollBy(-h/2, true)
	case "page_cursor_half_down":
		m.scrollBy(h/2, true)
	case "scroll_up":
		m.scrollBy(-max(count, 1), false)
	case "scroll_down":
		m.scrollBy(max(count, 1), false)
	case "align_view_top", "align_view_center", "align_view_bottom":
		w := m.win
		t := w.b.ed.Text()
		line := t.ByteToLine(w.b.ed.Selection().PrimaryRange().Cursor(t))
		rel := 0
		switch name {
		case "align_view_center":
			rel = (h - 1) / 2
		case "align_view_bottom":
			rel = h - 1
		}
		w.top = max(line-rel, 0)
		m.scroll() // the margin still holds
	case "goto_window_top", "goto_window_center", "goto_window_bottom":
		m.gotoWindow(name, count)
	case "align_view_middle":
		w := m.win
		t := w.b.ed.Text()
		pos := w.b.ed.Selection().PrimaryRange().Cursor(t)
		col := editor.VisualColumn(t, pos, w.b.ed.TabWidth()) + m.hintWidth(w.b, t.LineStart(t.ByteToLine(pos)), pos)
		w.left = max(col-max(w.w-gutterWidth(w.b), 1)/2, 0)
	}
}

// scrollBy moves the view n lines (up for n < 0). With cursor, every
// selection moves along, keeping its column (extending in select mode);
// without, only a primary cursor the view leaves is put at its edge,
// inside the margin, as a point (or extended to there in select mode).
func (m *Model) scrollBy(n int, cursor bool) {
	w := m.win
	ed := w.b.ed
	t := ed.Text()
	h := m.textHeight()
	w.top = max(0, min(w.top+n, t.LenLines()-1))
	extend := ed.Mode().Name == "select"
	if cursor {
		sel := ed.Selection()
		ranges := make([]text.Range, len(sel.Ranges))
		for i, r := range sel.Ranges {
			ranges[i], _ = editor.MoveVertically(t, r, abs(n), n > 0, extend, -1, ed.TabWidth())
		}
		ed.SetSelection(text.Selection{Ranges: ranges, Primary: sel.Primary}.EnsureInvariants(t))
		m.scroll()
		return
	}
	mg := m.margin(h)
	sel := ed.Selection()
	r := sel.PrimaryRange()
	cur := r.Cursor(t)
	var head int
	if n > 0 {
		head = t.LineStart(min(w.top+mg, t.LenLines()-1))
		if head <= cur {
			return
		}
	} else {
		head = t.LineStart(min(w.top+h-mg-1, t.LenLines()-1))
		if head >= cur {
			return
		}
	}
	anchor := head
	if extend {
		anchor = r.Anchor
	}
	sel.Ranges = append([]text.Range(nil), sel.Ranges...)
	sel.Ranges[sel.Primary] = text.Range{Anchor: anchor, Head: head}
	ed.SetSelection(sel.EnsureInvariants(t))
	m.scroll()
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// gotoWindow puts the cursors at the start of the window's top (after the
// margin and count-1 more lines), middle or bottom line, as Helix's
// goto_window_*.
func (m *Model) gotoWindow(name string, count int) {
	w := m.win
	ed := w.b.ed
	t := ed.Text()
	h := m.textHeight()
	mg := m.margin(h)
	last := min(h-1, t.LenLines()-1-w.top) // the last line shown, from the top
	n := max(count, 1) - 1
	var row int
	switch name {
	case "goto_window_top":
		row = mg + n
	case "goto_window_center":
		row = last / 2
	default:
		row = max(last-(mg+n), 0)
	}
	row = min(max(row, mg), max(last-mg, 0))
	pos := t.LineStart(min(w.top+row, t.LenLines()-1))
	extend := ed.Mode().Name == "select"
	ed.SetSelection(ed.Selection().Transform(func(r text.Range) text.Range { return r.PutCursor(t, pos, extend) }))
	m.scroll()
}

// wrapWidth is the width a window soft-wraps its text at, 0 without.
func (m *Model) wrapWidth(w *window) int {
	if !m.softWrap {
		return 0
	}
	return max(w.w-gutterWidth(w.b), 1)
}

// scrollWrapped keeps the cursor's row on screen with the scroll margin,
// counting the rows of soft-wrapped lines.
func (m *Model) scrollWrapped(w *window, line, pos, h, mg, wrap int) {
	t := w.b.ed.Text()
	tab := w.b.ed.TabWidth()
	w.left = 0
	rows := func(l int) int { return editor.LayoutLine(t, l, wrap, tab).Rows() }
	curRow := editor.LayoutLine(t, line, wrap, tab).RowOf(pos)
	// above counts the rows from the window's top to the cursor's row.
	above := func() int {
		if line < w.top || (line == w.top && curRow < w.topRow) {
			return -1
		}
		n := -w.topRow
		for l := w.top; l < line; l++ {
			n += rows(l)
		}
		return n + curRow
	}
	if a := above(); a < mg {
		// Put the cursor's row mg rows below the top.
		w.top, w.topRow = line, curRow
		for k := 0; k < mg; k++ {
			if w.topRow > 0 {
				w.topRow--
			} else if w.top > 0 {
				w.top--
				w.topRow = rows(w.top) - 1
			}
		}
		return
	}
	for above() > h-mg-1 {
		if w.topRow+1 < rows(w.top) {
			w.topRow++
		} else {
			w.top, w.topRow = w.top+1, 0
		}
	}
}
