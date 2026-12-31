package editor

import (
	"slices"
	"sort"

	"github.com/rivo/uniseg"

	"github.com/hang-editor/hang/internal/text"
)

// WrapIndicator starts every continued row, as Helix's soft-wrap
// wrap-indicator.
const WrapIndicator = "↪ "

// Glyph is a grapheme of a laid out line: its bytes in the text (Len 0
// for the end of the text), the row of the line it is on and its column.
// IndentGuide marks an indent level in leading whitespace, as Helix's
// default indent-guides.character.
const IndentGuide = "│"

type Glyph struct {
	Pos, Len, Row, Col, Width int
	Text                      string // tabs and line breaks as spaces
	// Virtual is 1 + the index of the virtual text the glyph belongs to,
	// 0 for the document's text.
	Virtual int
}

// Virtual is text shown in a line that is not part of it, such as an
// inlay hint: before the grapheme at At, or after the line's end.
type Virtual struct {
	At   int
	Text string
}

// Layout is a line as soft wrap shows it: its glyphs in order, and for
// every row after the first the column of its wrap indicator. A Partial
// layout holds the line's first rows only (LayoutLinePart).
type Layout struct {
	Glyphs     []Glyph
	Indicators []int // Indicators[i] is the indicator column of row i+1
	Partial    bool
	// indent is the column wrapped rows are indented to (-1 until the
	// line's first non-blank), kept for LayoutLineFrom.
	indent int
}

// Covers reports whether the layout has the rows up to row complete and
// the grapheme at pos laid out (a negative row or pos asks nothing; both
// negative ask for the whole line), as LayoutLinePart was asked.
func (l Layout) Covers(row, pos int) bool {
	if row < 0 && pos < 0 {
		return !l.Partial
	}
	return !l.Partial || l.reaches(row, pos)
}

// reaches reports whether the glyphs so far are past row and pos.
func (l Layout) reaches(row, pos int) bool {
	n := len(l.Glyphs)
	return n > 0 && l.Glyphs[n-1].Row > row && (pos < 0 || l.Glyphs[n-1].Pos > pos)
}

// Rows counts the layout's rows.
func (l Layout) Rows() int { return len(l.Indicators) + 1 }

// RowStart is the column where text starts on row (after its indicator).
func (l Layout) RowStart(row int) int {
	if row == 0 {
		return 0
	}
	return l.Indicators[row-1] + uniseg.StringWidth(WrapIndicator)
}

// LayoutLine lays out a line of t, soft-wrapped at width columns when
// width > 0, as Helix's DocumentFormatter: words move to the next row
// whole unless longer than max-wrap (20 columns, at most a quarter of the
// width); continued rows keep the line's indent up to max-indent-retain
// (40 columns, at most two fifths of the width) and start with
// WrapIndicator. The line break, and the end of the text on the last
// line, take a column, so the cursor always has a place.
func LayoutLine(t text.Rope, line, width, tab int) Layout {
	return LayoutLineWith(t, line, width, tab, nil)
}

// LayoutLineWith lays out a line with virtual text (sorted by At), which
// wraps like the line's own text, as Helix's inlay hints do.
func LayoutLineWith(t text.Rope, line, width, tab int, virt []Virtual) Layout {
	return LayoutLinePart(t, line, width, tab, virt, -1, -1)
}

// LayoutLinePart lays out a line as LayoutLineWith, but when width > 0
// stops once the rows up to untilRow are complete and the grapheme at
// untilPos is laid out: rows never change for what comes after them, so
// a long line's first rows cost what they hold, not the whole line. With
// both negative it lays out the whole line.
func LayoutLinePart(t text.Rope, line, width, tab int, virt []Virtual, untilRow, untilPos int) Layout {
	return layoutLine(t, line, width, tab, virt, untilRow, untilPos, -1, nil)
}

// LayoutLineFrom lays out a line as LayoutLinePart (width > 0) or
// LayoutLineCols (width <= 0, untilCol), reusing prev, the same line's
// layout in an earlier version of the text with the same width, tab and
// virtual texts prevVirt, when the text changed only from byte changed
// on: the glyphs up to a word end before the change stay, and only the
// rest is laid out again. Typing near the end of a very long line then
// costs what follows the change, not the whole line. The result takes
// over prev's glyphs and writes over those after the ones it keeps:
// prev must not be used afterwards.
func LayoutLineFrom(prev Layout, prevVirt []Virtual, changed int, t text.Rope, line, width, tab int, virt []Virtual, untilRow, untilPos, untilCol int) Layout {
	if width > 0 {
		untilCol = -1
	}
	from := resumeFrom(prev, prevVirt, changed, t, virt)
	// A partial layout the kept glyphs already reach is cheap afresh, and
	// stops where it should: the kept glyphs may go past that.
	if from != nil {
		kept := Layout{Glyphs: from.glyphs}
		last := from.glyphs[len(from.glyphs)-1]
		if width > 0 && (untilRow >= 0 || untilPos >= 0) && kept.reaches(untilRow, untilPos) ||
			width <= 0 && untilCol >= 0 && last.Col >= untilCol {
			from = nil
		}
	}
	return layoutLine(t, line, width, tab, virt, untilRow, untilPos, untilCol, from)
}

// resume is where a layout goes on from: the glyphs kept, and the state
// after them.
type resume struct {
	glyphs     []Glyph
	indicators []int
	pos        int // the first byte to lay out
	row, col   int
	indent     int
	vi         int // the virtual texts already laid out
}

// resumeFrom finds the last glyph of prev before changed after which a
// layout can go on as if it had laid out the line from its start: a
// space, tab or line break of the text (words end there, and graphemes
// cannot join across it), with a non-blank before it (so the indent of
// wrapped rows is known) and the same virtual texts before it. Nil when
// there is none.
func resumeFrom(prev Layout, prevVirt []Virtual, changed int, t text.Rope, virt []Virtual) *resume {
	gs := prev.Glyphs
	blank := func(g Glyph) bool {
		switch t.Slice(g.Pos, g.Pos+g.Len) {
		case " ", "\t", "\n", "\r\n":
			return true
		}
		return false
	}
	// Back from the change: the last blank of the text before it, then a
	// non-blank before that.
	k := sort.Search(len(gs), func(i int) bool { return gs[i].Pos+gs[i].Len >= changed }) - 1
	for k >= 0 && (gs[k].Virtual != 0 || !blank(gs[k])) {
		k--
	}
	j := k - 1
	for j >= 0 && (gs[j].Virtual != 0 || blank(gs[j])) {
		j--
	}
	if k < 0 || j < 0 {
		return nil
	}
	g := prev.Glyphs[k]
	vi := 0
	for vi < len(prevVirt) && prevVirt[vi].At <= g.Pos {
		vi++
	}
	if len(virt) < vi {
		return nil
	}
	for j := 0; j < vi; j++ {
		if virt[j] != prevVirt[j] {
			return nil
		}
	}
	if vi < len(virt) && virt[vi].At <= g.Pos {
		return nil // a virtual text the prefix lacks
	}
	return &resume{
		glyphs: prev.Glyphs[:k+1], indicators: prev.Indicators[:g.Row:g.Row],
		pos: g.Pos + g.Len, row: g.Row, col: g.Col + g.Width, indent: prev.indent, vi: vi,
	}
}

// LayoutLineCols lays out a line without soft wrap up to the grapheme
// reaching column untilCol, all of it when untilCol < 0: what a window
// scrolled to its columns shows of a very long line.
func LayoutLineCols(t text.Rope, line, tab int, virt []Virtual, untilCol int) Layout {
	return layoutLine(t, line, 0, tab, virt, -1, -1, untilCol, nil)
}

// CoversCols reports whether an unwrapped layout reaches column col, as
// LayoutLineCols was asked (col < 0 asks for the whole line).
func (l Layout) CoversCols(col int) bool {
	n := len(l.Glyphs)
	return !l.Partial || col >= 0 && n > 0 && l.Glyphs[n-1].Col >= col
}

func layoutLine(t text.Rope, line, width, tab int, virt []Virtual, untilRow, untilPos, untilCol int, from *resume) Layout {
	whole := width <= 0 && untilCol < 0 || width > 0 && untilRow < 0 && untilPos < 0
	start, end := t.LineStart(line), t.Len()
	if line < t.LenLines()-1 {
		end = t.LineStart(line + 1)
	}
	if from != nil {
		start = from.pos
	}
	type gr struct {
		pos, n, w int
		s         string
		space, nl bool
		virt      int
	}
	// A line has at most as many graphemes as bytes: one allocation, not
	// a slice doubling through a long line. Of a partial layout, what was
	// asked for: the graphemes up to untilPos, and about width of them a
	// row up to untilRow.
	capacity := end - start + 1
	if !whole {
		want := 4096
		if untilPos >= start {
			want = max(want, untilPos-start+64)
		}
		if untilRow >= 0 && width > 0 {
			want = max(want, (untilRow+2)*width)
		}
		capacity = min(capacity, want)
	}
	gs := make([]gr, 0, capacity)
	vi := 0
	if from != nil {
		vi = from.vi
	}
	addVirtual := func(before int) {
		for ; vi < len(virt) && virt[vi].At <= before; vi++ {
			st := -1
			for vs := virt[vi].Text; len(vs) > 0; {
				var g string
				var w int
				g, vs, w, st = uniseg.FirstGraphemeClusterInString(vs, st)
				gs = append(gs, gr{virt[vi].At, 0, max(w, 1), g, g == " ", false, vi + 1})
			}
		}
	}
	// The graphemes are read as the wrapping needs them (ensure), so a
	// partial layout reads only the start of the line.
	s, pos, state := t.Slice(start, end), start, -1
	exhausted, lastNL := false, false
	if from != nil {
		last := from.glyphs[len(from.glyphs)-1]
		lastNL = t.Slice(last.Pos, last.Pos+last.Len) != " " && t.Slice(last.Pos, last.Pos+last.Len) != "\t"
	}
	ensure := func(i int) bool {
		for len(gs) <= i && !exhausted {
			if len(s) == 0 {
				if end == t.Len() && !lastNL {
					addVirtual(t.Len())
					gs = append(gs, gr{t.Len(), 0, 1, " ", true, true, 0}) // the end of the text
				}
				addVirtual(int(^uint(0) >> 1)) // after the line's end
				exhausted = true
				break
			}
			var g string
			var w int
			if c := s[0]; c < 0x80 && c != '\r' && (len(s) == 1 || s[1] < 0x80) {
				// ASCII followed by ASCII is a grapheme of its own, one
				// column wide (control characters take one too, below).
				g, s, w, state = s[:1], s[1:], 1, -1
			} else {
				g, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
			}
			nl := g == "\n" || g == "\r\n"
			addVirtual(pos)
			gs = append(gs, gr{pos, len(g), max(w, 1), g, nl || g == " " || g == "\t", nl, 0})
			lastNL = nl
			pos += len(g)
		}
		return i < len(gs)
	}
	if whole {
		ensure(int(^uint(0) >> 1))
	}
	widthOf := func(g gr, col int) (int, string) {
		switch {
		case g.s == "\t":
			w := TabStop(col, tab)
			return w, spaces(w)
		case g.nl && g.virt == 0:
			return 1, " "
		}
		return g.w, g.s
	}

	out := Layout{Glyphs: make([]Glyph, 0, max(len(gs), capacity)), indent: -1}
	row, vcol, indent := 0, 0, -1
	rowStart := 0 // the column the row's text starts after a wrap
	if from != nil {
		out.Glyphs = slices.Grow(from.glyphs, capacity) // prev's array: what followed is overwritten
		out.Indicators = append([]int(nil), from.indicators...)
		row, vcol, indent = from.row, from.col, from.indent
		if row > 0 {
			rowStart = out.Indicators[row-1]
		}
	}
	if width <= 0 {
		col := vcol
		for i := 0; ensure(i); i++ {
			g := gs[i]
			w, txt := widthOf(g, col)
			out.Glyphs = append(out.Glyphs, Glyph{g.pos, g.n, 0, col, w, txt, g.virt})
			if !whole && col >= untilCol {
				out.Partial = ensure(i + 1)
				break
			}
			col += w
		}
		return out
	}
	maxWrap := min(20, width/4)
	maxIndent := min(40, width*2/5)
	indicator := uniseg.StringWidth(WrapIndicator)
	var word []Glyph
	i := 0
	for ensure(i) {
		word = word[:0]
		ww := 0
		for {
			c := vcol + ww
			if c >= width {
				if ww > maxWrap {
					if c > width && len(word) > 1 { // the last grapheme overflows: it starts the next word
						i--
						ww -= word[len(word)-1].Width
						word = word[:len(word)-1]
						break
					}
					// A word of one grapheme that overflows a row with
					// text before it goes to the next row; pushed back
					// to start a word of its own, it would overflow
					// again, forever. One wider than a whole row stays.
					if !(c > width && len(word) == 1 && vcol > rowStart) {
						break
					}
				}
				carry := 0
				if indent < 0 {
					indent = 0
				} else if indent <= maxIndent {
					carry = indent
				}
				row++
				out.Indicators = append(out.Indicators, carry)
				vcol, ww, rowStart = carry, indicator, carry
				for k := range word {
					w, txt := widthOf(gs[i-len(word)+k], vcol+ww)
					word[k].Row, word[k].Col, word[k].Width, word[k].Text = row, vcol+ww, w, txt
					ww += w
				}
				c = vcol + ww
			}
			if !ensure(i) {
				break
			}
			g := gs[i]
			i++
			if !g.space && indent < 0 {
				indent = vcol
			}
			w, txt := widthOf(g, c)
			word = append(word, Glyph{g.pos, g.n, row, c, w, txt, g.virt})
			ww += w
			if g.space {
				break
			}
		}
		out.Glyphs = append(out.Glyphs, word...)
		vcol += ww
		if !whole && out.reaches(untilRow, untilPos) {
			out.Partial = ensure(i) // more of the line, not laid out
			if out.Partial {
				break
			}
		}
	}
	out.indent = indent
	return out
}

func spaces(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}

// visualRowCol finds pos in a layout: its row and column.
func (l Layout) visualRowCol(pos int) (int, int) {
	for _, g := range l.Glyphs {
		if g.Virtual == 0 && pos < g.Pos+max(g.Len, 1) {
			return g.Row, g.Col
		}
	}
	if n := len(l.Glyphs); n > 0 {
		g := l.Glyphs[n-1]
		return g.Row, g.Col
	}
	return 0, 0
}

// PosAt is the position at column col of row, as Helix's
// char_idx_at_visual_offset: the grapheme covering col, the row's last
// one if the row is shorter, the row's first if col is in its indent.
func (l Layout) PosAt(row, col int) int {
	last := -1
	for _, g := range l.Glyphs {
		if g.Virtual > 0 {
			continue
		}
		if g.Row != row {
			if g.Row > row {
				break
			}
			continue
		}
		if last < 0 && col < g.Col {
			return g.Pos
		}
		last = g.Pos
		if col < g.Col+g.Width {
			return g.Pos
		}
	}
	return max(last, 0)
}

// RowOf is the row of a layout pos is on.
func (l Layout) RowOf(pos int) int { r, _ := l.visualRowCol(pos); return r }

// MoveVisually moves a range count rows down or up, as Helix's
// move-visual-line-down/up: rows of soft-wrapped lines count, and the
// goal is the column within a row. Without wrapping (width 0) it is
// MoveVertically.
func MoveVisually(t text.Rope, r text.Range, count int, down, extend bool, goal, tab, width int) (text.Range, int) {
	if width <= 0 {
		return MoveVertically(t, r, count, down, extend, goal, tab)
	}
	return MoveVisuallyWith(t, r, count, down, extend, goal, func(line, untilRow, untilPos int) Layout {
		return LayoutLinePart(t, line, width, tab, nil, untilRow, untilPos)
	})
}

// MoveVisuallyWith is MoveVisually with the layouts of lines given by
// layout, which may remember them, and lays out only the rows of a line
// up to untilRow and the grapheme at untilPos (LayoutLinePart; both
// negative for the whole line). A move in a very long line lays out the
// rows up to where it goes, not the whole line.
func MoveVisuallyWith(t text.Rope, r text.Range, count int, down, extend bool, goal int, layout func(line, untilRow, untilPos int) Layout) (text.Range, int) {
	pos := r.Cursor(t)
	line := t.ByteToLine(pos)
	l := layout(line, -1, pos)
	row, col := l.visualRowCol(pos)
	if goal >= 0 {
		col = goal
	}
	if down && l.Partial {
		l = layout(line, row+count, pos)
	}
	for ; count > 0; count-- {
		if down {
			if row+1 < l.Rows() {
				row++
			} else if line+1 < t.LenLines() {
				line++
				l, row = layout(line, count-1, -1), 0
			} else {
				break
			}
		} else {
			if row > 0 {
				row--
			} else if line > 0 {
				line--
				l = layout(line, -1, -1) // its last row
				row = l.Rows() - 1
			} else {
				break
			}
		}
	}
	newPos := l.PosAt(row, col)
	if extend && t.LineStart(line) == t.Len() {
		return r, col
	}
	return r.PutCursor(t, newPos, extend), col
}

var (
	MoveVisualLineDown = &Motion{Name: "move-visual-line-down", Help: "Move down", Vertical: true, Linewise: true,
		VerticalMove: func(in MotionInput) (text.Range, int) {
			if in.WrapWidth <= 0 {
				return MoveVerticallyWith(in.Text, in.Range, in.Ctx.Count, true, in.Extend, in.Goal, in.TabWidth, in.Columns)
			}
			if in.Layout != nil {
				return MoveVisuallyWith(in.Text, in.Range, in.Ctx.Count, true, in.Extend, in.Goal, in.Layout)
			}
			return MoveVisually(in.Text, in.Range, in.Ctx.Count, true, in.Extend, in.Goal, in.TabWidth, in.WrapWidth)
		}}
	MoveVisualLineUp = &Motion{Name: "move-visual-line-up", Help: "Move up", Vertical: true, Linewise: true,
		VerticalMove: func(in MotionInput) (text.Range, int) {
			if in.WrapWidth <= 0 {
				return MoveVerticallyWith(in.Text, in.Range, in.Ctx.Count, false, in.Extend, in.Goal, in.TabWidth, in.Columns)
			}
			if in.Layout != nil {
				return MoveVisuallyWith(in.Text, in.Range, in.Ctx.Count, false, in.Extend, in.Goal, in.Layout)
			}
			return MoveVisually(in.Text, in.Range, in.Ctx.Count, false, in.Extend, in.Goal, in.TabWidth, in.WrapWidth)
		}}
)

// SetSoftWrap sets the width the text is soft-wrapped at, for the visual
// line motions; 0 turns it off.
func (e *Editor) SetSoftWrap(width int) { e.wrapWidth = width }

// LayoutSource lays out a line of the editor's current text, as
// LayoutLinePart without virtual text, perhaps remembering layouts.
type LayoutSource func(line, width, tab, untilRow, untilPos int) Layout

// SetColumns has the vertical motions count columns with c; nil counts
// them from the lines' starts.
func (e *Editor) SetColumns(c Columns) { e.columns = c }

// SetLayoutSource has the visual line motions take their layouts from
// f, so that a very long line drawn already is not laid out again for
// a move; nil lays lines out anew.
func (e *Editor) SetLayoutSource(f LayoutSource) { e.layoutSource = f }

// layoutFor is how a motion lays out lines at the soft wrap width.
func (e *Editor) layoutFor() func(line, untilRow, untilPos int) Layout {
	f, width, tab := e.layoutSource, e.wrapWidth, e.TabWidth()
	if f == nil || width <= 0 {
		return nil
	}
	return func(line, untilRow, untilPos int) Layout { return f(line, width, tab, untilRow, untilPos) }
}
