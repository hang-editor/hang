package editor

import (
	"slices"

	"github.com/hang-editor/hang/internal/text"
)

// Helix's expand-selection and shrink-selection. Without a syntax tree,
// the app asks the language server for selection ranges, or the editor
// grows through brackets, quotes, the line and the whole text.

var (
	// ExpandSelection asks the app to grow every selection: LSP
	// selectionRange when a server offers it, else ExpandByBrackets.
	ExpandSelection = lspAction("expand-selection", "expand-selection", "Expand selection to parent syntax node")
	ShrinkSelection = &Action{Name: "shrink-selection", Help: "Shrink selection to previously expanded syntax node", Run: func(e *Editor, c Ctx) {
		n := len(e.expansions)
		if n == 0 {
			return
		}
		prev := e.expansions[n-1]
		e.expansions = e.expansions[:n-1]
		if selectionContains(e.sel, prev) {
			e.SetSelection(prev)
		} else {
			e.expansions = nil // they cannot be shrunk to any more
		}
	}}
)

// ExpandTo selects sel, remembering the current selection for
// shrink-selection, unless nothing changes.
func (e *Editor) ExpandTo(sel text.Selection) {
	sel = sel.EnsureInvariants(e.text)
	if slices.Equal(sel.Ranges, e.sel.Ranges) && sel.Primary == e.sel.Primary {
		return
	}
	e.expansions = append(e.expansions, e.sel)
	e.SetSelection(sel)
}

// ExpandByBrackets grows every selection to the smallest enclosing
// bracket or quote pair, inside first, then around; then to its line and
// to the whole text.
func (e *Editor) ExpandByBrackets() {
	t := e.text
	sel := e.sel
	sel.Ranges = append([]text.Range(nil), sel.Ranges...)
	for i, r := range sel.Ranges {
		sel.Ranges[i] = expandRange(t, r)
	}
	e.ExpandTo(sel)
}

// selectionContains is Helix's Selection::contains: every range of inner
// lies within a range of outer.
func selectionContains(outer, inner text.Selection) bool {
	for _, in := range inner.Ranges {
		ok := false
		for _, out := range outer.Ranges {
			if out.From() <= in.From() && in.To() <= out.To() {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// expandRange returns the smallest candidate that strictly contains r.
func expandRange(t text.Rope, r text.Range) text.Range {
	from, to := r.From(), r.To()
	best := text.Range{Anchor: 0, Head: t.Len()}
	consider := func(f, e int) {
		if f <= from && to <= e && e-f > to-from && e-f < best.To()-best.From() {
			best = text.Range{Anchor: f, Head: e}
		}
	}
	src := textString(t.String()) // the scans may read the whole text
	for _, ch := range "([{<\"'`" {
		for n := 1; n <= 16; n++ {
			o, c, ok := pairPositionsIn(t, src, ch, r, n)
			if !ok {
				break
			}
			inner := text.NextGraphemeBoundary(t, o)
			outer := text.NextGraphemeBoundary(t, c)
			consider(inner, c)
			consider(o, outer)
			if o <= from && to <= outer {
				break // larger counts only grow
			}
		}
	}
	line := t.ByteToLine(r.Cursor(t))
	if t.ByteToLine(from) == t.ByteToLine(max(to-1, from)) {
		start, end := t.LineStart(line), t.LineEnd(line)
		if s, ok := FirstNonWhitespace(t, line); ok {
			consider(s, end)
		}
		consider(start, end)
		consider(start, t.LineStart(line+1))
	}
	if best.From() == 0 && best.To() == t.Len() && from == 0 && to == t.Len() {
		return r
	}
	if r.Head < r.Anchor {
		return text.Range{Anchor: best.To(), Head: best.From()}
	}
	return best
}
