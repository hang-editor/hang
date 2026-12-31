package app

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/text"
)

// margin is how many rows stay visible above and below the cursor (the
// scrolloff option), less in small windows.
func (m *Model) margin(h int) int { return min(m.scrolloff, (h-1)/2) }

// scrollView runs a view command, as Helix's commands of the same names.
func (m *Model) scrollView(name string, count int) {
	h := m.textHeight()
	switch name {
	case "page-up":
		m.scrollBy(-h, false)
	case "page-down":
		m.scrollBy(h, false)
	case "half-page-up":
		m.scrollBy(-h/2, false)
	case "half-page-down":
		m.scrollBy(h/2, false)
	case "page-cursor-up":
		m.scrollBy(-h, true)
	case "page-cursor-down":
		m.scrollBy(h, true)
	case "page-cursor-half-up":
		m.scrollBy(-h/2, true)
	case "page-cursor-half-down":
		m.scrollBy(h/2, true)
	case "scroll-up":
		m.scrollBy(-max(count, 1), false)
	case "scroll-down":
		m.scrollBy(max(count, 1), false)
	case "align-view-top", "align-view-center", "align-view-bottom":
		w := m.win
		t := w.b.ed.Text()
		cur := m.vposOf(w, w.b.ed.Selection().PrimaryRange().Cursor(t))
		rel := 0
		switch name {
		case "align-view-center":
			rel = (h - 1) / 2
		case "align-view-bottom":
			rel = h - 1
		}
		top, _ := m.step(w, cur, -rel)
		w.setTop(top)
		m.scroll() // the margin still holds
	case "goto-window-top", "goto-window-center", "goto-window-bottom":
		m.gotoWindow(name, count)
	case "align-view-middle":
		w := m.win
		t := w.b.ed.Text()
		pos := w.b.ed.Selection().PrimaryRange().Cursor(t)
		col := w.b.visualColumn(pos) + m.hintWidth(w.b, t.LineStart(t.ByteToLine(pos)), pos)
		w.left = max(col-max(w.w-gutterWidth(w.b), 1)/2, 0)
	}
}

// vpos is a row of the screen's text: a line and, with soft wrap, a row
// of it.
type vpos struct{ line, row int }

// rows counts the rows of a line in w: one without soft wrap.
func (m *Model) rows(w *window, line int) int {
	wrap := m.wrapWidth(w)
	if wrap == 0 {
		return 1
	}
	return m.lineLayout(w, line, wrap).Rows()
}

// step moves v n rows down (up for n < 0), stopping at the text's first
// and last rows. It returns where it got and how many rows it moved.
func (m *Model) step(w *window, v vpos, n int) (vpos, int) {
	last := w.b.ed.Text().LenLines() - 1
	moved := 0
	ed := w.b.ed
	for ; n > 0; n-- {
		next := v.line + 1
		for next <= last && ed.Hidden(next) { // folded lines take no rows
			next++
		}
		if v.row+1 < m.rows(w, v.line) {
			v.row++
		} else if next <= last {
			v = vpos{next, 0}
		} else {
			break
		}
		moved++
	}
	for ; n < 0; n++ {
		prev := v.line - 1
		for prev > 0 && ed.Hidden(prev) {
			prev--
		}
		if v.row > 0 {
			v.row--
		} else if prev >= 0 {
			v = vpos{prev, m.rows(w, prev) - 1}
		} else {
			break
		}
		moved++
	}
	return v, moved
}

// rowStart is the position of a row's first grapheme.
func (m *Model) rowStart(w *window, v vpos) int {
	t := w.b.ed.Text()
	v.line = min(v.line, t.LenLines()-1)
	wrap := m.wrapWidth(w)
	if wrap == 0 || v.row == 0 {
		return t.LineStart(v.line)
	}
	for _, g := range m.lineLayoutTo(w, v.line, wrap, v.row, -1).Glyphs {
		if g.Row == v.row {
			return g.Pos
		}
	}
	return t.LineStart(v.line)
}

// vposOf is the row pos is on.
func (m *Model) vposOf(w *window, pos int) vpos {
	t := w.b.ed.Text()
	line := t.ByteToLine(pos)
	wrap := m.wrapWidth(w)
	if wrap == 0 {
		return vpos{line, 0}
	}
	return vpos{line, m.lineLayoutTo(w, line, wrap, -1, pos).RowOf(pos)}
}

func (w *window) topV() vpos { return vpos{w.top, w.topRow} }

func (w *window) setTop(v vpos) { w.top, w.topRow = v.line, v.row }

// scrollBy moves the view n rows (up for n < 0). With cursor, every
// selection moves along, keeping its column (extending in select mode);
// without, only a primary cursor the view leaves is put at its edge,
// inside the margin, as a point (or extended to there in select mode).
func (m *Model) scrollBy(n int, cursor bool) {
	w := m.win
	ed := w.b.ed
	t := ed.Text()
	h := m.textHeight()
	top, _ := m.step(w, w.topV(), n)
	w.setTop(top)
	extend := ed.Mode().Name == "select"
	if cursor {
		sel := ed.Selection()
		ranges := make([]text.Range, len(sel.Ranges))
		for i, r := range sel.Ranges {
			if wrap := m.wrapWidth(w); wrap > 0 {
				layout := m.editorLayouts(ed)
				ranges[i], _ = editor.MoveVisuallyWith(t, r, abs(n), n > 0, extend, -1, func(line, untilRow, untilPos int) editor.Layout {
					return layout(line, wrap, ed.TabWidth(), untilRow, untilPos)
				})
			} else {
				ranges[i], _ = editor.MoveVerticallyWith(t, r, abs(n), n > 0, extend, -1, ed.TabWidth(), bufferColumns{w.b})
			}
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
		v, _ := m.step(w, top, mg)
		head = m.rowStart(w, v)
		if head <= cur {
			return
		}
	} else {
		v, _ := m.step(w, top, h-mg-1)
		head = m.rowStart(w, v)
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
// margin and count-1 more rows), middle or bottom row, as Helix's
// goto_window_*.
func (m *Model) gotoWindow(name string, count int) {
	w := m.win
	ed := w.b.ed
	t := ed.Text()
	h := m.textHeight()
	mg := m.margin(h)
	_, last := m.step(w, w.topV(), h-1) // the last row shown, from the top
	n := max(count, 1) - 1
	var row int
	switch name {
	case "goto-window-top":
		row = mg + n
	case "goto-window-center":
		row = last / 2
	default:
		row = max(last-(mg+n), 0)
	}
	row = min(max(row, mg), max(last-mg, 0))
	v, _ := m.step(w, w.topV(), row)
	pos := m.rowStart(w, v)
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
	w.left = 0
	rows := func(l int) int {
		if w.b.ed.Hidden(l) { // folded lines take no rows
			return 0
		}
		return m.lineLayout(w, l, wrap).Rows()
	}
	curRow := m.lineLayoutTo(w, line, wrap, -1, pos).RowOf(pos)
	// above counts the rows from the window's top to the cursor's row,
	// stopping once past limit: a far jump must not lay out every line
	// in between.
	above := func(limit int) int {
		if line < w.top || (line == w.top && curRow < w.topRow) {
			return -1
		}
		n := -w.topRow + curRow
		for l := w.top; l < line && n <= limit; l++ {
			n += rows(l)
		}
		return n
	}
	// rowsAbove puts the window's top n rows above the cursor's row, or
	// at the start of the text.
	rowsAbove := func(n int) {
		w.top, w.topRow = line, curRow
		for k := 0; k < n; k++ {
			if w.topRow > 0 {
				w.topRow--
			} else if w.top > 0 {
				w.top--
				for w.top > 0 && w.b.ed.Hidden(w.top) {
					w.top--
				}
				w.topRow = rows(w.top) - 1
			}
		}
	}
	switch a := above(h); {
	case a < mg: // the cursor's row mg rows below the top
		rowsAbove(mg)
	case a > h-mg-1: // or mg rows above the bottom
		rowsAbove(h - mg - 1)
	}
}

// lineLayout lays out a line of w at wrap columns (0: not wrapped). The
// inlay hints, swatches and code lenses of a wrapped line are part of it,
// so they wrap with the text; virtualStyles gives their styles.
func (m *Model) lineLayout(w *window, line, wrap int) editor.Layout {
	l, _ := m.lineLayoutStyled(w, line, wrap, -1, -1, -1)
	return l
}

// lineLayoutTo is the layout of a line's first rows, up to untilRow and
// the grapheme at untilPos (editor.LayoutLinePart): in a very long line,
// what a window shows or where the cursor is costs what it holds.
func (m *Model) lineLayoutTo(w *window, line, wrap, untilRow, untilPos int) editor.Layout {
	l, _ := m.lineLayoutStyled(w, line, wrap, untilRow, untilPos, -1)
	return l
}

// lineLayoutStyled is a line's layout and its virtual texts' styles:
// with soft wrap up to untilRow and untilPos (see lineLayoutTo), without
// it up to column untilCol (editor.LayoutLineCols); all of it when they
// are negative.
func (m *Model) lineLayoutStyled(w *window, line, wrap, untilRow, untilPos, untilCol int) (editor.Layout, []*lipgloss.Style) {
	t := w.b.ed.Text()
	if wrap == 0 {
		key := layoutKey{ed: w.b.ed, version: w.b.ed.Version(), line: line, tab: w.b.ed.TabWidth()}
		if l, ok := m.layouts[key]; ok && l.CoversCols(untilCol) {
			return l, nil
		}
		l := m.layoutFromLast(w, key, nil, func(prev *lastLayout, changed int) editor.Layout {
			if prev == nil {
				return editor.LayoutLineCols(t, line, key.tab, nil, untilCol)
			}
			return editor.LayoutLineFrom(prev.l, nil, changed, t, line, 0, key.tab, nil, -1, -1, untilCol)
		})
		m.keepLayout(key, l)
		return l, nil
	}
	start, end := t.LineStart(line), t.LineStart(line+1)
	to := end // the last line has no line break to draw hints before
	if line < t.LenLines()-1 {
		to = end - 1
	}
	var virt []editor.Virtual
	var styles []*lipgloss.Style
	for _, h := range m.lineHints(w.b, start, to) {
		virt = append(virt, editor.Virtual{At: h.at, Text: h.label})
		styles = append(styles, hintStyle(h))
	}
	if ls := w.b.lenses.on(start, max(end, start+1)); len(ls) > 0 && w.b.lenses.version == w.b.ed.Version() {
		virt = append(virt, editor.Virtual{At: int(^uint(0) >> 1), Text: lensLabel(ls)})
		styles = append(styles, &styleHint)
	}
	if bl := m.blameLabel(w, line); bl != "" {
		virt = append(virt, editor.Virtual{At: int(^uint(0) >> 1), Text: bl})
		styles = append(styles, &styleHint)
	}
	if iv := m.inlineValueLabel(w, line); iv != "" {
		virt = append(virt, editor.Virtual{At: int(^uint(0) >> 1), Text: iv})
		styles = append(styles, &styleInlineValue)
	}
	key := layoutKey{ed: w.b.ed, version: w.b.ed.Version(), line: line, wrap: wrap, tab: w.b.ed.TabWidth()}
	if len(virt) > 0 {
		var sb strings.Builder
		for _, v := range virt {
			fmt.Fprintf(&sb, "%d\x00%s\x00", v.At, v.Text)
		}
		key.virtual = sb.String()
	}
	if l, ok := m.layouts[key]; ok && l.Covers(untilRow, untilPos) {
		return l, styles
	}
	l := m.layoutFromLast(w, key, virt, func(prev *lastLayout, changed int) editor.Layout {
		if prev == nil {
			return editor.LayoutLinePart(t, line, wrap, key.tab, virt, untilRow, untilPos)
		}
		return editor.LayoutLineFrom(prev.l, prev.virt, changed, t, line, wrap, key.tab, virt, untilRow, untilPos, -1)
	})
	m.keepLayout(key, l)
	return l, styles
}

// lastLayout is the last layout made of a line, in whatever version of
// the text, for laying the line out again after an edit (layoutFromLast).
type lastLayout struct {
	key  layoutKey // its key in Model.layouts
	l    editor.Layout
	virt []editor.Virtual
}

// lastKey is what a line's last layout is kept by: its version aside.
type lastKey struct {
	ed         *editor.Editor
	line, wrap int
	tab        int
}

// layoutFromLast lays out a line with lay, given the line's last layout
// and where the text changed since when the change leaves the line's
// start and number as they were, so only what follows a change is laid
// out again; nil when it cannot be reused. It keeps the result as the
// line's last layout.
func (m *Model) layoutFromLast(w *window, key layoutKey, virt []editor.Virtual, lay func(prev *lastLayout, changed int) editor.Layout) editor.Layout {
	lk := lastKey{key.ed, key.line, key.wrap, key.tab}
	var prev *lastLayout
	changed := -1
	if p, ok := m.lastLayouts[lk]; ok && p.key.version == key.version && p.l.Partial {
		// more rows of the same text than laid out: go on from them
		prev, changed = &p, w.b.ed.Text().Len()
		delete(m.layouts, p.key)
	} else if ok && p.key.version != key.version {
		if first, ok := key.ed.FirstChangeSince(p.key.version); ok {
			changed = first
			if changed > w.b.ed.Text().LineStart(key.line) {
				prev = &p
				// The new layout writes over the old one's glyphs.
				delete(m.layouts, p.key)
			}
		}
	}
	l := lay(prev, changed)
	if m.lastLayouts == nil || len(m.lastLayouts) >= 4096 {
		m.lastLayouts = map[lastKey]lastLayout{}
	}
	m.lastLayouts[lk] = lastLayout{key, l, virt}
	return l
}

// editorLayouts gives ed's visual line motions the layouts drawing keeps:
// a very long line, laid out once to be drawn, is not laid out again at
// every j and k.
func (m *Model) editorLayouts(ed *editor.Editor) editor.LayoutSource {
	return func(line, width, tab, untilRow, untilPos int) editor.Layout {
		key := layoutKey{ed: ed, version: ed.Version(), line: line, wrap: width, tab: tab}
		if l, ok := m.layouts[key]; ok && l.Covers(untilRow, untilPos) {
			return l
		}
		l := editor.LayoutLinePart(ed.Text(), line, width, tab, nil, untilRow, untilPos)
		m.keepLayout(key, l)
		return l
	}
}

// layoutKey is what a line's layout depends on: the text's version, the
// widths, and the hints, lenses and blame laid out with it.
type layoutKey struct {
	ed                       *editor.Editor
	version, line, wrap, tab int
	virtual                  string
}

// keepLayout remembers a line's layout, so drawing, scrolling and moving
// lay out a long line once rather than each time they ask. The cache is
// emptied when it grows large: layouts of old versions are never asked
// for again.
func (m *Model) keepLayout(key layoutKey, l editor.Layout) {
	if m.layouts == nil || len(m.layouts) >= 4096 {
		m.layouts = map[layoutKey]editor.Layout{}
	}
	m.layouts[key] = l
}

// scrollFolded keeps the cursor's line on screen with the scroll margin
// when lines are folded away, counting only the lines shown.
func (m *Model) scrollFolded(w *window, line, h, mg int) {
	ed := w.b.ed
	w.topRow = 0
	for w.top > 0 && ed.Hidden(w.top) {
		w.top--
	}
	// up moves the top up k shown lines.
	up := func(k int) {
		for k > 0 && w.top > 0 {
			w.top--
			if !ed.Hidden(w.top) {
				k--
			}
		}
	}
	// shown counts the shown lines from the top to line, up to h.
	shown := func() int {
		n := 0
		for l := w.top; l < line && n <= h; l++ {
			if !ed.Hidden(l) {
				n++
			}
		}
		return n
	}
	switch {
	case line < w.top || shown() < mg:
		w.top = line
		up(mg)
	case shown() > h-mg-1:
		w.top = line
		up(h - mg - 1)
	}
}

// columnMarkEvery is about how far apart visualColumn keeps marks in a
// long line.
const columnMarkEvery = 64 << 10

// visualColumn is editor.VisualColumn of pos in b's text, counted from
// the closest mark before it kept from earlier counts while the text
// before the mark is unchanged: typing at the end of a very long line,
// or moving back in it, then does not count the whole line on every key.

func (b *buffer) visualColumn(pos int) int {
	t, tab := b.ed.Text(), b.ed.TabWidth()
	start := t.LineStart(t.ByteToLine(pos))
	b.columnMarks()
	c := &b.colMarks
	i := sort.Search(len(c.marks), func(i int) bool { return c.marks[i].Pos > pos })
	from := editor.ColumnMark{Pos: start}
	if i > 0 && c.marks[i-1].Pos >= start {
		from = c.marks[i-1]
	}
	col, found := editor.VisualColumnMarks(t, from, pos, tab, columnMarkEvery)
	if len(c.marks)+len(found) > 4096 {
		c.marks = found
	} else if len(found) > 0 {
		c.marks = slices.Concat(c.marks[:i], found, c.marks[i:])
	}
	return col
}

// columnMarks are b's column marks that are right for its text now.
func (b *buffer) columnMarks() []editor.ColumnMark {
	c, tab := &b.colMarks, b.ed.TabWidth()
	if !c.ok || c.tab != tab {
		c.marks = nil
	} else if c.version != b.ed.Version() {
		// a mark stays right while the text up to its grapheme's first
		// character is unchanged
		if first, ok := b.ed.FirstChangeSince(c.version); !ok {
			c.marks = nil
		} else if first >= 0 {
			c.marks = c.marks[:sort.Search(len(c.marks), func(i int) bool { return c.marks[i].Pos >= first })]
		}
	}
	c.version, c.tab, c.ok = b.ed.Version(), tab, true
	return c.marks
}

// bufferColumns counts the columns of a buffer's text from its column
// marks, for the vertical motions (editor.Columns).
type bufferColumns struct{ b *buffer }

func (c bufferColumns) Column(pos int) int { return c.b.visualColumn(pos) }

func (c bufferColumns) MarkBefore(start, end, col int) editor.ColumnMark {
	marks := c.b.columnMarks()
	i := sort.Search(len(marks), func(i int) bool { return marks[i].Pos >= start })
	j := sort.Search(len(marks), func(j int) bool { return marks[j].Pos > end })
	// within a line the marks' columns grow with their positions
	k := i + sort.Search(max(j-i, 0), func(k int) bool { return marks[i+k].Col > col })
	if k > i {
		return marks[k-1]
	}
	return editor.ColumnMark{Pos: start}
}
