package editor

import (
	"unicode"

	"github.com/hang-editor/hang/internal/text"
	"github.com/rivo/uniseg"
)

// The functions here follow helix-core's movement.rs (MPL-2.0), translated
// from char indices to byte offsets. Each returns the range Helix's normal
// mode would select.

// WordTarget is where a word motion stops.
type WordTarget int

const (
	NextWordStart WordTarget = iota
	NextWordEnd
	PrevWordStart
	PrevWordEnd
	NextLongWordStart
	NextLongWordEnd
	PrevLongWordStart
	PrevLongWordEnd
	NextSubWordStart
	NextSubWordEnd
	PrevSubWordStart
	PrevSubWordEnd
)

func (w WordTarget) backward() bool {
	switch w {
	case PrevWordStart, PrevWordEnd, PrevLongWordStart, PrevLongWordEnd, PrevSubWordStart, PrevSubWordEnd:
		return true
	}
	return false
}

func isWordBoundary(a, b rune) bool { return text.Categorize(a) != text.Categorize(b) }

func isLongWordBoundary(a, b rune) bool {
	ca, cb := text.Categorize(a), text.Categorize(b)
	if (ca == text.Word && cb == text.Punctuation) || (ca == text.Punctuation && cb == text.Word) {
		return false
	}
	return ca != cb
}

func isSubWordBoundary(a, b rune, forward bool) bool {
	ca, cb := text.Categorize(a), text.Categorize(b)
	if ca == text.Word && cb == text.Word {
		if (a == '_') != (b == '_') {
			return true
		}
		if forward {
			return unicode.IsLower(a) && unicode.IsUpper(b)
		}
		return unicode.IsUpper(a) && unicode.IsLower(b)
	}
	return ca != cb
}

func reachedTarget(target WordTarget, prev, next rune) bool {
	eol := func(c rune) bool { return c == '\n' }
	ws := text.IsWhitespace
	switch target {
	case NextWordStart, PrevWordEnd:
		return isWordBoundary(prev, next) && (eol(next) || !ws(next))
	case NextWordEnd, PrevWordStart:
		return isWordBoundary(prev, next) && (!ws(prev) || eol(next))
	case NextLongWordStart, PrevLongWordEnd:
		return isLongWordBoundary(prev, next) && (eol(next) || !ws(next))
	case NextLongWordEnd, PrevLongWordStart:
		return isLongWordBoundary(prev, next) && (!ws(prev) || eol(next))
	case NextSubWordStart:
		return isSubWordBoundary(prev, next, true) && (eol(next) || !(ws(next) || next == '_'))
	case PrevSubWordEnd:
		return isSubWordBoundary(prev, next, false) && (eol(next) || !(ws(next) || next == '_'))
	case NextSubWordEnd:
		return isSubWordBoundary(prev, next, true) && (!(ws(prev) || prev == '_') || eol(next))
	case PrevSubWordStart:
		return isSubWordBoundary(prev, next, false) && (!(ws(prev) || prev == '_') || eol(next))
	}
	return false
}

// rangeToTarget walks from origin's head in the motion's direction until the
// target is reached. It changes the anchor only when the head starts on a
// boundary.
func rangeToTarget(t text.Rope, target WordTarget, origin text.Range) text.Range {
	back := target.backward()
	// next returns the character in the walking direction at p, and the
	// position after it.
	next := func(p int) (rune, int, bool) {
		if back {
			c, n := t.RuneBefore(p)
			return c, p - n, n > 0
		}
		c, n := t.RuneAt(p)
		return c, p + n, n > 0
	}
	behind := func(p int) (rune, bool) {
		if back {
			c, n := t.RuneAt(p)
			return c, n > 0
		}
		c, n := t.RuneBefore(p)
		return c, n > 0
	}

	anchor, head := origin.Anchor, origin.Head
	prev, hasPrev := behind(head)
	for {
		c, np, ok := next(head)
		if !ok || c != '\n' {
			break
		}
		prev, hasPrev, head = c, true, np
	}
	if hasPrev && prev == '\n' {
		anchor = head
	}
	headStart := head
	for {
		c, np, ok := next(head)
		if !ok {
			break
		}
		if !hasPrev || reachedTarget(target, prev, c) {
			if head != headStart {
				break
			}
			anchor = head
		}
		prev, hasPrev, head = c, true, np
	}
	return text.Range{Anchor: anchor, Head: head}
}

// WordMove moves count words towards target.
func WordMove(t text.Rope, r text.Range, count int, target WordTarget) text.Range {
	back := target.backward()
	if (back && r.Head == 0) || (!back && r.Head == t.Len()) {
		return r
	}
	var start text.Range
	switch {
	case back && r.Anchor < r.Head:
		start = text.Range{Anchor: r.Head, Head: text.PrevGraphemeBoundary(t, r.Head)}
	case back:
		start = text.Range{Anchor: text.NextGraphemeBoundary(t, r.Head), Head: r.Head}
	case r.Anchor < r.Head:
		start = text.Range{Anchor: text.PrevGraphemeBoundary(t, r.Head), Head: r.Head}
	default:
		start = text.Range{Anchor: r.Head, Head: text.NextGraphemeBoundary(t, r.Head)}
	}
	cur := start
	for i := 0; i < count; i++ {
		n := rangeToTarget(t, target, cur)
		if n == cur {
			break
		}
		cur = n
	}
	return cur
}

// findNthNext returns the position of the n-th ch at or after pos.
func findNthNext(t text.Rope, ch rune, pos, n int) (int, bool) {
	if pos >= t.Len() || n <= 0 {
		return 0, false
	}
	for ; n > 0; n-- {
		for {
			c, size := t.RuneAt(pos)
			if size == 0 {
				return 0, false
			}
			pos += size
			if c == ch {
				break
			}
		}
	}
	_, size := t.RuneBefore(pos)
	return pos - size, true
}

// findNthPrev returns the position of the n-th ch before pos.
func findNthPrev(t text.Rope, ch rune, pos, n int) (int, bool) {
	if pos <= 0 || n <= 0 {
		return 0, false
	}
	for ; n > 0; n-- {
		for {
			c, size := t.RuneBefore(pos)
			if size == 0 {
				return 0, false
			}
			pos -= size
			if c == ch {
				break
			}
		}
	}
	return pos, true
}

// FindChar finds the count-th ch after (or before) the cursor of r. With
// inclusive it stops on ch, otherwise next to it, as f and t do.
func FindChar(t text.Rope, r text.Range, ch rune, count int, forward, inclusive bool) (int, bool) {
	start := r.Head
	if r.Anchor < r.Head {
		_, n := t.RuneBefore(r.Head)
		start -= n
	}
	if forward {
		_, n := t.RuneAt(start)
		pos := start + n
		if inclusive {
			return findNthNext(t, ch, pos, count)
		}
		if c, n := t.RuneAt(pos); n > 0 && c == ch {
			count++
		}
		found, ok := findNthNext(t, ch, pos, count)
		if !ok {
			return 0, false
		}
		_, n = t.RuneBefore(found)
		return found - n, true
	}
	if inclusive {
		return findNthPrev(t, ch, start, count)
	}
	if c, n := t.RuneBefore(start); n > 0 && c == ch {
		count++
	}
	found, ok := findNthPrev(t, ch, start, count)
	if !ok {
		return 0, false
	}
	_, n := t.RuneAt(found)
	return min(found+n, t.Len()), true
}

// DefaultTabWidth is the visual width of a tab stop unless configured.
const DefaultTabWidth = 4

// VisualColumn returns the screen column of pos within its line, with tab
// stops tab columns apart.
func VisualColumn(t text.Rope, pos, tab int) int {
	col, _ := VisualColumnFrom(t, ColumnMark{t.LineStart(t.ByteToLine(pos)), 0}, pos, tab)
	return col
}

// ColumnMark is a grapheme's start in a line and its visual column.
type ColumnMark struct{ Pos, Col int }

// VisualColumnFrom is VisualColumn counted from a grapheme's start in
// pos's line instead of the line's start. It also returns the start of
// the grapheme before pos (or from), to count from next time: a mark
// stays right while the text up to and including its grapheme's first
// character is unchanged, as breaks between graphemes depend on what
// precedes them and one character after.
func VisualColumnFrom(t text.Rope, from ColumnMark, pos, tab int) (int, ColumnMark) {
	col, last := from.Col, from
	s := t.Slice(from.Pos, pos)
	state := -1
	for p := from.Pos; len(s) > 0; {
		var cluster string
		var width int
		cluster, s, width, state = uniseg.FirstGraphemeClusterInString(s, state)
		last = ColumnMark{p, col}
		col += clusterWidth(cluster, width, col, tab)
		p += len(cluster)
	}
	return col, last
}

// VisualColumnMarks is VisualColumnFrom, and also returns marks to count
// from next time: one about every every bytes from from on, then the
// start of the grapheme before pos, in order. With them a column further
// back in a very long line is counted from close by.
func VisualColumnMarks(t text.Rope, from ColumnMark, pos, tab, every int) (int, []ColumnMark) {
	col, last := from.Col, from
	var marks []ColumnMark
	s := t.Slice(from.Pos, pos)
	state, next := -1, from.Pos+every
	for p := from.Pos; len(s) > 0; {
		var cluster string
		var width int
		cluster, s, width, state = uniseg.FirstGraphemeClusterInString(s, state)
		last = ColumnMark{p, col}
		if p >= next && len(s) > 0 {
			marks = append(marks, last)
			next = p + every
		}
		col += clusterWidth(cluster, width, col, tab)
		p += len(cluster)
	}
	if last != from {
		marks = append(marks, last)
	}
	return col, marks
}

func clusterWidth(cluster string, width, col, tab int) int {
	if cluster == "\t" {
		return TabStop(col, tab)
	}
	return max(width, 1)
}

// atVisualColumn returns the position in [start, end] whose grapheme covers
// column col, or end if the line is shorter.
func atVisualColumn(t text.Rope, start, end, col, tab int) int {
	return atVisualColumnFrom(t, ColumnMark{Pos: start}, end, col, tab)
}

// atVisualColumnFrom is atVisualColumn counting from a mark in the line
// at or left of col.
func atVisualColumnFrom(t text.Rope, from ColumnMark, end, col, tab int) int {
	s := t.Slice(from.Pos, end)
	pos, c := from.Pos, from.Col
	state := -1
	for len(s) > 0 {
		var cluster string
		var width int
		cluster, s, width, state = uniseg.FirstGraphemeClusterInString(s, state)
		w := clusterWidth(cluster, width, c, tab)
		if c+w > col {
			return pos
		}
		c += w
		pos += len(cluster)
	}
	return end
}

// MoveVertically moves the cursor count lines up or down, keeping to the
// goal column. goal is the column to aim for, or -1 to use the current one;
// the column used is returned for the next vertical move.
func MoveVertically(t text.Rope, r text.Range, count int, down, extend bool, goal, tab int) (text.Range, int) {
	return MoveVerticallyWith(t, r, count, down, extend, goal, tab, nil)
}

// Columns counts the visual columns of a text from marks kept along its
// lines, so that a column far into a very long line is not counted from
// the line's start.
type Columns interface {
	// Column is the visual column of pos in its line.
	Column(pos int) int
	// MarkBefore is the last mark in [start, end], a line's part, at or
	// left of column col; {start, 0} when there is none.
	MarkBefore(start, end, col int) ColumnMark
}

// MoveVerticallyWith is MoveVertically with the columns counted by cols,
// or from the lines' starts when it is nil.
func MoveVerticallyWith(t text.Rope, r text.Range, count int, down, extend bool, goal, tab int, cols Columns) (text.Range, int) {
	pos := r.Cursor(t)
	line := t.ByteToLine(pos)
	col := goal
	if goal < 0 {
		if cols != nil {
			col = cols.Column(pos)
		} else {
			col = VisualColumn(t, pos, tab)
		}
	}
	target := line - count
	if down {
		target = line + count
	}
	last := t.LenLines() - 1
	target = max(0, min(target, last))
	start := t.LineStart(target)
	end := t.Len()
	if target < last {
		// The cursor may rest on the line break, but not beyond it.
		end = text.PrevGraphemeBoundary(t, t.LineStart(target+1))
	}
	from := ColumnMark{Pos: start}
	if cols != nil {
		from = cols.MarkBefore(start, end, col)
	}
	newPos := atVisualColumnFrom(t, from, end, col, tab)
	if extend && t.LineStart(target) == t.Len() {
		return r, col
	}
	return r.PutCursor(t, newPos, extend), col
}

// LineContentEnd is the end of line's content, before its line break.
func LineContentEnd(t text.Rope, line int) int { return t.LineEnd(line) }

// FirstNonWhitespace returns the first position on line that is not a space
// or tab, if any.
func FirstNonWhitespace(t text.Rope, line int) (int, bool) {
	start, end := t.LineStart(line), t.LineEnd(line)
	for pos := start; pos < end; {
		c, n := t.RuneAt(pos)
		if c != ' ' && c != '\t' {
			return pos, true
		}
		pos += n
	}
	return 0, false
}

// TabStop is how wide a tab at column col is, with stops tab columns
// apart (DefaultTabWidth for tab < 1).
func TabStop(col, tab int) int {
	if tab < 1 {
		tab = DefaultTabWidth
	}
	return tab - col%tab
}
