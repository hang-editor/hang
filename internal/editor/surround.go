package editor

import (
	"slices"
	"sort"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// Helix's surround commands: m s, m r and m d.

// surroundPositions is Helix's get_surround_pos: the open and close
// position of the nth pair of ch around every selection, in pairs.
func surroundPositions(t text.Rope, sel text.Selection, ch rune, n int) ([]int, string) {
	var pos []int
	for _, r := range sel.Ranges {
		if ch == 'm' { // the closest pair
			from, to, ok := closestPair(t, r, n)
			if !ok {
				return nil, "Surround pair not found around all cursors"
			}
			if slices.Contains(pos, from) || slices.Contains(pos, to) {
				return nil, "Cursors overlap for a single surround pair range"
			}
			pos = append(pos, from, to)
			continue
		}
		if t.LenChars() < 2 {
			return nil, "Surround pair not found around all cursors"
		}
		if r.To() >= t.Len() {
			return nil, "Cursor range exceeds text length"
		}
		open, close := pairOf(ch)
		if open == close {
			if c, _ := t.RuneAt(r.Cursor(t)); c == open {
				return nil, "Cursor on ambiguous surround pair"
			}
		}
		from, to, ok := pairPositions(t, ch, r, n)
		if !ok {
			return nil, "Surround pair not found around all cursors"
		}
		for _, p := range pos {
			if p == from || p == to {
				return nil, "Cursors overlap for a single surround pair range"
			}
		}
		pos = append(pos, min(from, to), max(from, to))
	}
	return pos, ""
}

// surroundChar is what m r and m d accept: a character, not enter or tab.
func surroundChar(arg string) (rune, bool) {
	ch := []rune(arg)[0]
	return ch, ch != '\n' && ch != '\t'
}

var (
	SurroundAdd = &Action{Name: "surround_add", Help: "Surround add", Arg: true, Run: func(e *Editor, c Ctx) {
		ch := []rune(c.Arg)[0]
		if ch == '\t' {
			return
		}
		o, cl := pairOf(ch)
		open, close := string(o), string(cl) // enter surrounds with line breaks
		t := e.text
		var edits []text.Edit
		var ranges []text.Range
		offs := 0
		for _, r := range e.sel.Ranges {
			edits = append(edits, text.Edit{From: r.From(), To: r.From(), Text: open}, text.Edit{From: r.To(), To: r.To(), Text: close})
			from, to := offs+r.From(), offs+r.To()+len(open)+len(close)
			if r.Head < r.Anchor {
				ranges = append(ranges, text.Range{Anchor: to, Head: from})
			} else {
				ranges = append(ranges, text.Range{Anchor: from, Head: to})
			}
			offs += len(open) + len(close)
		}
		e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), &text.Selection{Ranges: ranges, Primary: e.sel.Primary})
		e.exitSelectMode()
	}}
	SurroundDelete = &Action{Name: "surround_delete", Help: "Surround delete", Arg: true, Run: func(e *Editor, c Ctx) {
		ch, ok := surroundChar(c.Arg)
		if !ok {
			return
		}
		t := e.text
		pos, err := surroundPositions(t, e.sel, ch, c.Count)
		if err != "" {
			e.Fail(err)
			return
		}
		sort.Ints(pos)
		edits := make([]text.Edit, len(pos))
		for i, p := range pos {
			edits[i] = text.Edit{From: p, To: text.NextGraphemeBoundary(t, p)}
		}
		e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), nil)
		e.exitSelectMode()
	}}
	SurroundReplace = &Action{Name: "surround_replace", Help: "Surround replace", Arg: true, Run: func(e *Editor, c Ctx) {
		ch, ok := surroundChar(c.Arg)
		if !ok {
			return
		}
		t := e.text
		pos, err := surroundPositions(t, e.sel, ch, c.Count)
		if err != "" {
			e.Fail(err)
			return
		}
		// While waiting for the new pair, cursors show the old one.
		before := e.sel
		points := make([]text.Range, len(pos))
		for i, p := range pos {
			points[i] = text.Point(p)
		}
		e.SetSelection(text.Selection{Ranges: points, Primary: before.Primary * 2})
		e.AwaitOr(func(arg string) {
			to, ok := surroundChar(arg)
			if !ok {
				e.SetSelection(before)
				return
			}
			open, close := pairOf(to)
			type change struct {
				at int
				ch rune
			}
			var cs []change
			for i := 0; i < len(pos); i += 2 {
				cs = append(cs, change{pos[i], open}, change{pos[i+1], close})
			}
			sort.Slice(cs, func(a, b int) bool { return cs[a].at < cs[b].at })
			edits := make([]text.Edit, len(cs))
			for i, x := range cs {
				edits[i] = text.Edit{From: x.at, To: text.NextGraphemeBoundary(e.text, x.at), Text: string(x.ch)}
			}
			e.SetSelection(before)
			e.Apply(text.NewChangeSet(e.text.Len(), mergeEdits(edits)), nil)
			e.exitSelectMode()
		}, func() { e.SetSelection(before) })
	}}
)
