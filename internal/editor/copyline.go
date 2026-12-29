package editor

import "code.knabel.dev/zirric-lang/hang/internal/text"

// copySelectionOnLine adds a copy of each range count lines below (or
// above) it, at the same columns, skipping lines too short to hold it, as
// Helix's copy_selection_on_next_line.
func (e *Editor) copySelectionOnLine(count int, down bool) {
	t := e.text
	lines := t.LenLines()
	var out []text.Range
	primary := 0
	for i, r := range e.sel.Ranges {
		out = append(out, r)
		if i == e.sel.Primary {
			primary = len(out) - 1
		}
		// The block cursor's grapheme and the anchor's, as Helix reads them.
		head, anchor := r.Head, r.Anchor
		if r.Anchor < r.Head {
			head = text.PrevGraphemeBoundary(t, r.Head)
		} else if r.Anchor > 0 {
			anchor = text.PrevGraphemeBoundary(t, r.Anchor)
		}
		hl, hc := t.ByteToLine(head), VisualColumn(t, head, e.TabWidth())
		al, ac := t.ByteToLine(anchor), VisualColumn(t, anchor, e.TabWidth())
		height := max(hl, al) - min(hl, al) + 1
		for sels, k := 0, 0; sels < count; k++ {
			offset := (k + 1) * height
			var ar, hr int
			if down {
				ar, hr = al+offset, hl+offset
				if ar >= lines || hr >= lines {
					break
				}
			} else {
				if al < offset || hl < offset {
					break
				}
				ar, hr = al-offset, hl-offset
			}
			a := atVisualColumn(t, t.LineStart(ar), t.LineEnd(ar), ac, e.TabWidth())
			h := atVisualColumn(t, t.LineStart(hr), t.LineEnd(hr), hc, e.TabWidth())
			if VisualColumn(t, a, e.TabWidth()) != ac || VisualColumn(t, h, e.TabWidth()) != hc {
				continue // too short
			}
			if i == e.sel.Primary {
				primary = len(out)
			}
			out = append(out, text.Point(a).PutCursor(t, h, true))
			sels++
		}
	}
	e.SetSelection(text.Selection{Ranges: out, Primary: primary}.EnsureInvariants(t))
}

var (
	CopySelectionOnNextLine = &Action{Name: "copy_selection_on_next_line", Help: "Copy selection on next line", Run: func(e *Editor, c Ctx) {
		e.copySelectionOnLine(c.Count, true)
	}}
	CopySelectionOnPrevLine = &Action{Name: "copy_selection_on_prev_line", Help: "Copy selection on previous line", Run: func(e *Editor, c Ctx) {
		e.copySelectionOnLine(c.Count, false)
	}}
)
