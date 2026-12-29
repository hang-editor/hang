package editor

import (
	"sort"
	"strings"
	"unicode"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// Selection commands of Helix that change which text is selected, or
// reorder or reshape it, ported from helix-term's commands.rs.
var (
	JoinSelections = &Action{Name: "join_selections", Help: "Join lines inside selection", Run: func(e *Editor, c Ctx) {
		e.joinSelections(false)
	}}
	JoinSelectionsSpace = &Action{Name: "join_selections_space", Help: "Join lines inside selection and select spaces", Run: func(e *Editor, c Ctx) {
		e.joinSelections(true)
	}}
	RemovePrimarySelection = &Action{Name: "remove_primary_selection", Help: "Remove primary selection", Run: func(e *Editor, c Ctx) {
		if len(e.sel.Ranges) == 1 {
			e.Fail("no selections remaining")
			return
		}
		i := e.sel.Primary
		ranges := append(append([]text.Range(nil), e.sel.Ranges[:i]...), e.sel.Ranges[i+1:]...)
		// Helix's Selection::remove makes the previous range primary.
		e.SetSelection(text.Selection{Ranges: ranges, Primary: max(i-1, 0)})
	}}
	AlignSelections = &Action{Name: "align_selections", Help: "Align selections in column", Run: func(e *Editor, c Ctx) {
		e.alignSelections()
	}}
	TrimSelections = &Action{Name: "trim_selections", Help: "Trim whitespace from selections", Run: func(e *Editor, c Ctx) {
		e.trimSelections()
	}}
	RotateSelectionsBackward = &Action{Name: "rotate_selections_backward", Help: "Rotate selections backward", Run: func(e *Editor, c Ctx) {
		n := len(e.sel.Ranges)
		s := e.sel
		s.Primary = (s.Primary + (max(n-c.Count, 0) % n)) % n
		e.SetSelection(s)
	}}
	RotateSelectionsForward = &Action{Name: "rotate_selections_forward", Help: "Rotate selections forward", Run: func(e *Editor, c Ctx) {
		s := e.sel
		s.Primary = (s.Primary + c.Count) % len(s.Ranges)
		e.SetSelection(s)
	}}
	RotateSelectionContentsBackward = &Action{Name: "rotate_selection_contents_backward", Help: "Rotate selections contents backward", Run: func(e *Editor, c Ctx) {
		e.reorderContents(c, false)
	}}
	RotateSelectionContentsForward = &Action{Name: "rotate_selection_contents_forward", Help: "Rotate selection contents forward", Run: func(e *Editor, c Ctx) {
		e.reorderContents(c, true)
	}}
	EnsureSelectionsForward = &Action{Name: "ensure_selections_forward", Help: "Ensure all selections face forward", Run: func(e *Editor, c Ctx) {
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range { return r.WithDirection(true) }))
	}}
	MergeSelections = &Action{Name: "merge_selections", Help: "Merge selections", Run: func(e *Editor, c Ctx) {
		rs := e.sel.Ranges
		e.SetSelection(text.Selection{Ranges: []text.Range{helixMerge(rs[0], rs[len(rs)-1])}})
	}}
	MergeConsecutiveSelections = &Action{Name: "merge_consecutive_selections", Help: "Merge consecutive selections", Run: func(e *Editor, c Ctx) {
		e.mergeConsecutive()
	}}
	ExtendToLineBounds = &Action{Name: "extend_to_line_bounds", Help: "Extend selection to line bounds", Run: func(e *Editor, c Ctx) {
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			first, last := r.LineRange(t)
			return text.Range{Anchor: t.LineStart(first), Head: t.LineStart(min(last+1, t.LenLines()))}.WithDirection(r.Forward())
		}))
	}}
	ShrinkToLineBounds = &Action{Name: "shrink_to_line_bounds", Help: "Shrink selection to line bounds", Run: func(e *Editor, c Ctx) {
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			first, last := r.LineRange(t)
			if first == last {
				return r
			}
			start, end := t.LineStart(first), t.LineStart(min(last+1, t.LenLines()))
			if start != r.From() {
				start = t.LineStart(min(first+1, t.LenLines()))
			}
			if end != r.To() {
				end = t.LineStart(last)
			}
			return text.Range{Anchor: start, Head: end}.WithDirection(r.Forward())
		}))
	}}
	SwitchToLowercase = &Action{Name: "switch_to_lowercase", Help: "Switch to lowercase", Run: func(e *Editor, c Ctx) {
		e.replaceEach(strings.ToLower)
		e.exitSelectMode()
	}}
	SwitchToUppercase = &Action{Name: "switch_to_uppercase", Help: "Switch to uppercase", Run: func(e *Editor, c Ctx) {
		e.replaceEach(strings.ToUpper)
		e.exitSelectMode()
	}}
	DeleteSelectionNoYank = &Action{Name: "delete_selection_noyank", Help: "Delete selection without yanking", Run: func(e *Editor, c Ctx) {
		e.deleteSelection(c, false)
		e.exitSelectMode()
	}}
	ChangeSelectionNoYank = &Action{Name: "change_selection_noyank", Help: "Change selection without yanking", Run: func(e *Editor, c Ctx) {
		linewise := e.selectionIsLinewise()
		e.deleteSelection(c, false)
		if linewise {
			e.open(Ctx{Count: 1}, false)
			return
		}
		e.SetMode("insert")
	}}
)

// helixMerge is Helix's Range::merge: backward when both are, else
// forward over both.
func helixMerge(a, b text.Range) text.Range {
	if a.Anchor > a.Head && b.Anchor > b.Head {
		return text.Range{Anchor: max(a.Anchor, b.Anchor), Head: min(a.Head, b.Head)}
	}
	return text.Range{Anchor: min(a.From(), b.From()), Head: max(a.To(), b.To())}
}

func (e *Editor) mergeConsecutive() {
	primary := e.sel.PrimaryRange()
	var out []text.Range
	for _, r := range e.sel.Ranges {
		if n := len(out); n > 0 && out[n-1].To() == r.From() {
			merged := helixMerge(r, out[n-1])
			if out[n-1] == primary || r == primary {
				primary = merged
			}
			out[n-1] = merged
			continue
		}
		out = append(out, r)
	}
	p := 0
	for i, r := range out {
		if r == primary {
			p = i
		}
	}
	e.SetSelection(text.Selection{Ranges: out, Primary: p})
}

// joinSelections joins the lines each selection covers (with the next
// line for a selection on one line), putting one space between them
// unless the joined line is blank. A joined line's line comment token is
// removed when it is the one the comment so far uses, as Helix does.
func (e *Editor) joinSelections(selectSpace bool) {
	t := e.text
	// Longest first, for Rust's /// before //.
	tokens := append([]string(nil), e.comments.Line...)
	sort.SliceStable(tokens, func(i, j int) bool { return len(tokens[i]) > len(tokens[j]) })
	tokenAt := func(pos int) string {
		for _, tok := range tokens {
			if t.Slice(pos, min(pos+len(tok), t.Len())) == tok {
				return tok
			}
		}
		return ""
	}
	type change struct {
		from, to int
		space    bool
	}
	var changes []change
	for _, r := range e.sel.Ranges {
		start, end := r.LineRange(t)
		if start == end {
			end = min(end+1, t.LenLines()-1)
		}
		current := tokenAt(skipBlanks(t, t.LineStart(start)))
		for line := start; line < end; line++ {
			from := t.LineEnd(line)
			to := skipBlanks(t, t.LineStart(line+1))
			if tok := tokenAt(to); tok != "" {
				if tok == current {
					to = skipBlanks(t, to+len(tok))
				} else {
					current = tok // a different comment: keep its token
				}
			}
			changes = append(changes, change{from, to, to != t.LineEnd(line+1)})
		}
	}
	if len(changes) == 0 {
		return
	}
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].from < changes[j].from })
	edits := make([]text.Edit, 0, len(changes))
	for i, ch := range changes {
		if i > 0 && ch == changes[i-1] {
			continue
		}
		ed := text.Edit{From: ch.from, To: ch.to}
		if ch.space {
			ed.Text = " "
		}
		edits = append(edits, ed)
	}
	cs := text.NewChangeSet(t.Len(), edits)
	if !selectSpace {
		e.Apply(cs, nil)
		return
	}
	var ranges []text.Range
	offset := 0
	for _, ed := range edits {
		if ed.Text != "" {
			ranges = append(ranges, text.Point(ed.From-offset))
			offset += ed.To - ed.From - 1
		} else {
			offset += ed.To - ed.From
		}
	}
	if len(ranges) == 0 {
		e.Apply(cs, nil)
		return
	}
	sel := text.Selection{Ranges: ranges}
	e.Apply(cs, &sel)
}

// skipBlanks is the first position from pos that is not a space or tab.
func skipBlanks(t text.Rope, pos int) int {
	for pos < t.Len() {
		if c := t.Slice(pos, pos+1); c != " " && c != "\t" {
			break
		}
		pos++
	}
	return pos
}

func (e *Editor) trimSelections() {
	t := e.text
	var ranges []text.Range
	for _, r := range e.sel.Ranges {
		frag := r.Fragment(t)
		if r.IsEmpty() || strings.TrimFunc(frag, unicode.IsSpace) == "" {
			continue
		}
		start := r.From() + len(frag) - len(strings.TrimLeftFunc(frag, unicode.IsSpace))
		end := r.From() + len(strings.TrimRightFunc(frag, unicode.IsSpace))
		ranges = append(ranges, text.Range{Anchor: start, Head: end}.WithDirection(r.Forward()))
	}
	if len(ranges) == 0 {
		e.SetSelection(text.Selection{Ranges: []text.Range{text.Point(e.sel.PrimaryRange().Cursor(t))}})
		return
	}
	primary := e.sel.PrimaryRange()
	idx := len(ranges) - 1
	for i, r := range ranges {
		if r.Overlaps(primary) {
			idx = i
			break
		}
	}
	e.SetSelection(text.Selection{Ranges: ranges, Primary: idx})
}

// alignSelections pads the selections on a line with spaces so the ones
// in the same column across lines start at the same screen column.
func (e *Editor) alignSelections() {
	t := e.text
	tab := e.TabWidth()
	type cell struct{ insert, col int }
	var columns [][]cell
	lastLine, col := -1, 0
	for _, r := range e.sel.Ranges {
		if t.ByteToLine(r.Head) != t.ByteToLine(r.Anchor) {
			e.Fail("align cannot work with multi line selections")
			return
		}
		line := t.ByteToLine(r.Head)
		if line == lastLine {
			col++
		} else {
			col = 0
		}
		if col >= len(columns) {
			columns = append(columns, nil)
		}
		columns[col] = append(columns[col], cell{r.From(), helixColumn(t, r.Head, tab)})
		lastLine = line
	}
	var edits []text.Edit
	if len(columns) > 0 {
		offs := make([]int, len(columns[0]))
		for _, column := range columns {
			maxCol := 0
			for row, c := range column {
				maxCol = max(maxCol, c.col+offs[row])
			}
			for row, c := range column {
				n := maxCol - (c.col + offs[row])
				if n == 0 {
					continue
				}
				offs[row] += n
				edits = append(edits, text.Edit{From: c.insert, To: c.insert, Text: strings.Repeat(" ", n)})
			}
		}
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].From < edits[j].From })
	e.Apply(text.NewChangeSet(t.Len(), edits), nil)
	e.exitSelectMode()
}

// helixColumn is Helix's visual_coords_at_pos column: one per character,
// tabs to the next stop.
func helixColumn(t text.Rope, pos, tab int) int {
	col := 0
	for _, r := range t.Slice(t.LineStart(t.ByteToLine(pos)), pos) {
		if r == '\t' {
			col += TabStop(col, tab)
		} else {
			col++
		}
	}
	return col
}

// reorderContents rotates the selected texts among the selections, in
// groups of count (all of them without a count).
func (e *Editor) reorderContents(c Ctx, forward bool) {
	t := e.text
	frags := e.sel.Fragments(t)
	group := len(frags)
	if c.HasCount {
		group = min(c.Count, len(frags))
	}
	for i := 0; i < len(frags); i += group {
		chunk := frags[i:min(i+group, len(frags))]
		if len(chunk) < 2 {
			continue
		}
		if forward {
			last := chunk[len(chunk)-1]
			copy(chunk[1:], chunk[:len(chunk)-1])
			chunk[0] = last
		} else {
			first := chunk[0]
			copy(chunk, chunk[1:])
			chunk[len(chunk)-1] = first
		}
	}
	edits := make([]text.Edit, len(frags))
	for i, r := range e.sel.Ranges {
		edits[i] = text.Edit{From: r.From(), To: r.To(), Text: frags[i]}
	}
	e.Apply(text.NewChangeSet(t.Len(), edits), nil)
}
