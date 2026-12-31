package editor

import (
	"sort"
	"strings"

	"github.com/hang-editor/hang/internal/text"
)

// Fold is a closed fold: lines hidden behind the line before them, the
// fold's header. From and To are the starts of the first and the last
// hidden line, so the fold moves with edits.
type Fold struct{ From, To int }

// Lines returns the first and the last hidden line.
func (f Fold) Lines(t text.Rope) (first, last int) {
	return t.ByteToLine(f.From), t.ByteToLine(f.To)
}

// foldRange is a range a language server says can fold, as the starts of
// its header line and of its last line, so it moves with edits.
type foldRange struct{ header, last int }

// SetFoldRanges sets the ranges of lines that z a folds, from a language
// server, by header and last line. Lines in none of them fold by
// indentation.
func (e *Editor) SetFoldRanges(ranges [][2]int) {
	e.foldRanges = nil
	n := e.text.LenLines()
	for _, r := range ranges {
		if r[0] >= 0 && r[0] < r[1] && r[1] < n {
			e.foldRanges = append(e.foldRanges, foldRange{e.text.LineStart(r[0]), e.text.LineStart(r[1])})
		}
	}
}

// serverFold picks the server's range for a line: the smallest one the
// line heads, else the smallest one the line is inside.
func (e *Editor) serverFold(line int) (header, first, last int, ok bool) {
	best, bestInside := -1, false
	size := 0
	for i, r := range e.foldRanges {
		h, l := e.text.ByteToLine(r.header), e.text.ByteToLine(r.last)
		heads, inside := h == line, h < line && line <= l
		if !heads && !inside {
			continue
		}
		// One the line heads beats one it is inside; then the smaller.
		if best < 0 || (bestInside && heads) || (bestInside == inside && l-h < size) {
			best, bestInside, size = i, inside, l-h
		}
	}
	if best < 0 {
		return 0, 0, 0, false
	}
	r := e.foldRanges[best]
	h, l := e.text.ByteToLine(r.header), e.text.ByteToLine(r.last)
	return h, h + 1, l, l > h
}

// Folds returns the closed folds, by position.
func (e *Editor) Folds() []Fold { return e.folds }

// FoldLines hides the lines first to last behind the line before first.
func (e *Editor) FoldLines(first, last int) {
	if first < 1 || last < first || last >= e.text.LenLines() {
		return
	}
	e.folds = append(e.folds, Fold{e.text.LineStart(first), e.text.LineStart(last)})
	sort.Slice(e.folds, func(i, j int) bool { return e.folds[i].From < e.folds[j].From })
}

// Hidden reports whether a line is inside a closed fold.
func (e *Editor) Hidden(line int) bool {
	for _, f := range e.folds {
		if first, last := f.Lines(e.text); first <= line && line <= last {
			return true
		}
	}
	return false
}

// FoldAfter returns the last line hidden behind a fold's header line, or
// false when line is no header. Folds inside a fold count as part of it.
func (e *Editor) FoldAfter(line int) (int, bool) {
	last, ok := -1, false
	for _, f := range e.folds {
		if first, l := f.Lines(e.text); first == line+1 && l > last {
			last, ok = l, true
		}
	}
	return last, ok
}

// mapFolds moves folds and the server's ranges through a change; a fold
// whose lines went away is dropped.
func (e *Editor) mapFolds(c text.ChangeSet) {
	if e.foldRanges != nil {
		ranges := e.foldRanges[:0]
		for _, r := range e.foldRanges {
			h := e.text.ByteToLine(c.MapPos(r.header, text.After))
			l := e.text.ByteToLine(c.MapPos(r.last, text.After))
			if h < l {
				ranges = append(ranges, foldRange{e.text.LineStart(h), e.text.LineStart(l)})
			}
		}
		e.foldRanges = ranges
	}
	out := e.folds[:0]
	for _, f := range e.folds {
		f = Fold{c.MapPos(f.From, text.After), c.MapPos(f.To, text.After)}
		first, last := f.Lines(e.text)
		if first >= 1 && first <= last {
			out = append(out, Fold{e.text.LineStart(first), e.text.LineStart(last)})
		}
	}
	e.folds = out
}

// revealSelection opens the folds the cursors are in, so what a command
// moved to is never hidden.
func (e *Editor) revealSelection() {
	if len(e.folds) == 0 {
		return
	}
	out := e.folds[:0]
	for _, f := range e.folds {
		first, last := f.Lines(e.text)
		hit := false
		for _, r := range e.sel.Ranges {
			if l := e.text.ByteToLine(r.Cursor(e.text)); first <= l && l <= last {
				hit = true
			}
		}
		if !hit {
			out = append(out, f)
		}
	}
	e.folds = out
}

// Unfold opens the folds whose header is line.
func (e *Editor) Unfold(line int) {
	out := e.folds[:0]
	for _, f := range e.folds {
		if first, _ := f.Lines(e.text); first != line+1 {
			out = append(out, f)
		}
	}
	e.folds = out
}

// RevealSelection opens the folds the cursors are in.
func (e *Editor) RevealSelection() { e.revealSelection() }

// lineIndent is the columns of a line's indentation, or -1 when the line
// is blank.
func (e *Editor) lineIndent(line int) int {
	t := e.text
	from, to := t.LineStart(line), t.Len()
	if line+1 < t.LenLines() {
		to = t.LineStart(line + 1)
	}
	s := strings.TrimRight(t.Slice(from, to), "\r\n")
	if strings.TrimSpace(s) == "" {
		return -1
	}
	col := 0
	for _, r := range s {
		switch r {
		case ' ':
			col++
		case '\t':
			col += e.TabWidth() - col%e.TabWidth()
		default:
			return col
		}
	}
	return col
}

// indentFold finds the block of lines indented deeper than a header: the
// line itself when the next lines are deeper, else the nearest less
// indented line above. It returns the header and the block's lines.
func (e *Editor) indentFold(line int) (header, first, last int, ok bool) {
	n := e.text.LenLines()
	next := func(l int) int { // the next non-blank line after l, or -1
		for l++; l < n; l++ {
			if e.lineIndent(l) >= 0 {
				return l
			}
		}
		return -1
	}
	header = -1
	if in := e.lineIndent(line); in >= 0 {
		if nl := next(line); nl >= 0 && e.lineIndent(nl) > in {
			header = line
		}
	}
	if header < 0 {
		in := e.lineIndent(line)
		if in < 0 { // a blank line belongs to the block after it
			if nl := next(line); nl >= 0 {
				in = e.lineIndent(nl)
			}
		}
		for l := line - 1; l >= 0; l-- {
			if li := e.lineIndent(l); li >= 0 && li < in {
				header = l
				break
			}
		}
	}
	if header < 0 {
		return 0, 0, 0, false
	}
	in := e.lineIndent(header)
	last = header
	for l := header + 1; l < n; l++ {
		li := e.lineIndent(l)
		if li >= 0 && li <= in {
			break
		}
		if li >= 0 {
			last = l // blank lines at the end stay shown
		}
	}
	return header, header + 1, last, last > header
}

var (
	ToggleFold = &Action{Name: "toggle-fold", Help: "Fold or unfold the block at the cursor", Run: func(e *Editor, c Ctx) {
		t := e.text
		line := t.ByteToLine(e.sel.PrimaryRange().Cursor(t))
		if _, ok := e.FoldAfter(line); ok {
			out := e.folds[:0]
			for _, f := range e.folds {
				if first, _ := f.Lines(t); first != line+1 {
					out = append(out, f)
				}
			}
			e.folds = out
			return
		}
		header, first, last, ok := e.serverFold(line)
		if !ok { // where the server knows of no range, by indentation
			header, first, last, ok = e.indentFold(line)
		}
		if !ok {
			e.Message = "Nothing to fold here."
			return
		}
		e.FoldLines(first, last)
		if line != header { // the cursor goes to the header, as in Vim
			e.SetSelection(text.Selection{Ranges: []text.Range{text.Point(t.LineStart(header) + max(e.lineIndent(header), 0))}})
		}
	}}
	OpenAllFolds = &Action{Name: "open-all-folds", Help: "Unfold every fold", Run: func(e *Editor, c Ctx) {
		e.folds = nil
	}}
	CloseAllFolds = &Action{Name: "close-all-folds", Help: "Fold every outermost block", Run: func(e *Editor, c Ctx) {
		e.folds = nil
		for _, b := range e.outerBlocks() {
			e.FoldLines(b[0]+1, b[1])
		}
		if len(e.folds) == 0 {
			e.Message = "Nothing to fold."
			return
		}
		// The cursors go to the headers of the folds they were in.
		t := e.text
		ranges := make([]text.Range, len(e.sel.Ranges))
		for i, r := range e.sel.Ranges {
			l := t.ByteToLine(r.Cursor(t))
			for e.Hidden(l) {
				l--
			}
			if l != t.ByteToLine(r.Cursor(t)) {
				r = text.Point(t.LineStart(l) + max(e.lineIndent(l), 0))
			}
			ranges[i] = r
		}
		e.SetSelection(text.Selection{Ranges: ranges, Primary: e.sel.Primary}.Normalize())
	}}
)

// verticalMove moves a range up or down as m does, stepping over closed
// folds as if they were one line.
func (e *Editor) verticalMove(m *Motion, in MotionInput) (text.Range, int) {
	if len(e.folds) == 0 {
		return m.VerticalMove(in)
	}
	t := e.text
	count := max(in.Ctx.Count, 1)
	r, goal := in.Range, in.Goal
	for ; count > 0; count-- {
		in.Range, in.Goal, in.Ctx.Count = r, goal, 1
		nr, ng := m.VerticalMove(in)
		from, to := t.ByteToLine(r.Cursor(t)), t.ByteToLine(nr.Cursor(t))
		if to != from && e.Hidden(to) {
			down := to > from
			target := to
			for target >= 0 && target < t.LenLines() && e.Hidden(target) {
				if down {
					target++
				} else {
					target--
				}
			}
			if target < 0 || target >= t.LenLines() {
				break // a fold at the end: nothing to move to
			}
			nr, ng = MoveVerticallyWith(t, r, abs(target-from), down, in.Extend, goal, in.TabWidth, in.Columns)
		}
		if nr == r {
			break
		}
		r, goal = nr, ng
	}
	return r, goal
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// outerBlocks are the blocks that are inside no other, by header and
// last line: the server's ranges when it named any, else the indented
// blocks.
func (e *Editor) outerBlocks() [][2]int {
	var blocks [][2]int
	if len(e.foldRanges) > 0 {
		for _, r := range e.foldRanges {
			blocks = append(blocks, [2]int{e.text.ByteToLine(r.header), e.text.ByteToLine(r.last)})
		}
	} else {
		for l := 0; l < e.text.LenLines(); l++ {
			if header, _, last, ok := e.indentFold(l); ok && header == l {
				blocks = append(blocks, [2]int{header, last})
			}
		}
	}
	sort.Slice(blocks, func(i, j int) bool {
		if blocks[i][0] != blocks[j][0] {
			return blocks[i][0] < blocks[j][0]
		}
		return blocks[i][1] > blocks[j][1] // the larger of two at one line
	})
	var out [][2]int
	for _, b := range blocks {
		if b[1] <= b[0] {
			continue
		}
		if len(out) > 0 && b[0] <= out[len(out)-1][1] {
			continue // inside the last outer block
		}
		out = append(out, b)
	}
	return out
}
