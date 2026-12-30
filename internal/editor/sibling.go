package editor

import "code.knabel.dev/zirric-lang/hang/internal/text"

// siblingAction is Helix's select_next_sibling and select_prev_sibling,
// without a syntax tree. A selection in a comma list (arguments,
// parameters, list items) goes to the next or previous entry of that
// list; elsewhere, it goes to the next or previous symbol of the
// language server at the same level, under the same parent.
func siblingAction(name, help string, forward bool) *Action {
	return &Action{Name: name, Help: help, Repeatable: true, Run: func(e *Editor, c Ctx) {
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			for n := 0; n < max(c.Count, 1); n++ {
				next, ok := argumentSibling(t, r, forward)
				if !ok {
					next, ok = e.symbolSibling(r, forward)
				}
				if !ok {
					break
				}
				r = next
			}
			return r
		}))
	}}
}

// argumentSibling is the entry after (or before) the one the selection
// starts in, in the innermost brackets around it.
func argumentSibling(t text.Rope, r text.Range, forward bool) (text.Range, bool) {
	starts, ends, ok := argumentEntries(t, r.From())
	if !ok || len(ends) < 2 {
		return r, false
	}
	k := entryAt(ends, r.From())
	if forward {
		k++
	} else {
		k--
	}
	if k < 0 || k >= len(ends) {
		return r, false
	}
	from, to := trimSpace(t, starts[k], ends[k])
	if from >= to {
		return r, false
	}
	return text.Range{Anchor: from, Head: to}, true
}

// symbolSibling is the symbol after (or before) the one the selection is
// in, under the same parent symbol, or at the top level.
func (e *Editor) symbolSibling(r text.Range, forward bool) (text.Range, bool) {
	spans := e.Symbols()
	// smallest is the smallest symbol holding [from, to) other than skip.
	smallest := func(from, to int, skip int) int {
		best := -1
		for i, s := range spans {
			if i != skip && s.From <= from && to <= s.To && (best < 0 || s.To-s.From < spans[best].To-spans[best].From) {
				best = i
			}
		}
		return best
	}
	cur := smallest(r.From(), r.To(), -1)
	parent := -1
	if cur >= 0 {
		parent = smallest(spans[cur].From, spans[cur].To, cur)
	} else {
		parent = smallest(r.From(), r.To(), -1)
	}
	found := -1
	for i, s := range spans {
		if i == cur || smallest(s.From, s.To, i) != parent {
			continue // not a sibling
		}
		if forward && s.From >= r.To() && (found < 0 || s.From < spans[found].From) ||
			!forward && s.To <= r.From() && (found < 0 || s.From > spans[found].From) {
			found = i
		}
	}
	if found < 0 {
		return r, false
	}
	return text.Range{Anchor: spans[found].From, Head: spans[found].To}, true
}

var (
	SelectNextSibling = siblingAction("select_next_sibling", "Select next sibling in the syntax tree", true)
	SelectPrevSibling = siblingAction("select_prev_sibling", "Select previous sibling in the syntax tree", false)
)
