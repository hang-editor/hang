package editor

import (
	"code.knabel.dev/zirric-lang/hang/internal/diff"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// SetDiff sets the changes against the version on disk or in git, which the
// program computes; nil means there is nothing to compare with.
func (e *Editor) SetDiff(hunks []diff.Hunk) { e.hunks = hunks }

// Diff returns the changes last set.
func (e *Editor) Diff() []diff.Hunk { return e.hunks }

// hunkRange selects a hunk's lines; a deletion selects the first character
// after it, as Helix does.
func hunkRange(t text.Rope, h diff.Hunk) text.Range {
	last := t.LenLines()
	start := t.LineStart(min(h.After.Start, last))
	if h.After.Len() == 0 {
		return text.Range{Anchor: start, Head: min(start+1, t.Len())}
	}
	return text.Range{Anchor: start, Head: t.LineStart(min(h.After.End, last))}
}

// nextHunk returns the first hunk starting below line, as Helix's
// next_hunk does.
func nextHunk(hunks []diff.Hunk, line int) int {
	for i, h := range hunks {
		if h.After.Start > line {
			return i
		}
	}
	return -1
}

// prevHunk returns the last hunk ending above line, so the one holding the
// cursor is skipped. A deletion ending at the line is skipped too: it is
// shown on that line.
func prevHunk(hunks []diff.Hunk, line int) int {
	for i := len(hunks) - 1; i >= 0; i-- {
		h := hunks[i].After
		if h.End < line || (h.End == line && h.Len() > 0) {
			return i
		}
	}
	return -1
}

// gotoChange moves each range count changes forward or backward from its
// cursor's line. In select mode it extends the range instead.
func (e *Editor) gotoChange(c Ctx, forward bool) {
	hunks := e.hunks
	t := e.text
	extend := e.Mode().Motion == Extend
	e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
		line := t.ByteToLine(r.Cursor(t))
		var idx int
		if forward {
			if idx = nextHunk(hunks, line); idx < 0 {
				return r
			}
			idx = min(idx+c.Count-1, len(hunks)-1)
		} else {
			if idx = prevHunk(hunks, line); idx < 0 {
				return r
			}
			idx = max(idx-(c.Count-1), 0)
		}
		nr := hunkRange(t, hunks[idx])
		if extend {
			head := nr.Head
			if nr.Head < r.Anchor {
				head = nr.Anchor
			}
			return text.Range{Anchor: r.Anchor, Head: head}
		}
		if !forward {
			nr = text.Range{Anchor: nr.Head, Head: nr.Anchor}
		}
		return nr
	}))
}

// gotoChangeAt selects the first or the last change alone.
func (e *Editor) gotoChangeAt(last bool) {
	if len(e.hunks) == 0 {
		return
	}
	h := e.hunks[0]
	if last {
		h = e.hunks[len(e.hunks)-1]
	}
	nr := hunkRange(e.text, h)
	e.SetSelection(text.Single(nr.Anchor, nr.Head))
}

var (
	GotoNextChange = &Action{Name: "goto_next_change", Help: "Goto next change", Repeatable: true, Run: func(e *Editor, c Ctx) {
		e.gotoChange(c, true)
	}}
	GotoPrevChange = &Action{Name: "goto_prev_change", Help: "Goto previous change", Repeatable: true, Run: func(e *Editor, c Ctx) {
		e.gotoChange(c, false)
	}}
	GotoFirstChange = &Action{Name: "goto_first_change", Help: "Goto first change", Run: func(e *Editor, c Ctx) {
		e.gotoChangeAt(false)
	}}
	GotoLastChange = &Action{Name: "goto_last_change", Help: "Goto last change", Run: func(e *Editor, c Ctx) {
		e.gotoChangeAt(true)
	}}
)
