package editor

import (
	"regexp"
	"strings"

	"github.com/hang-editor/hang/internal/text"
)

// Insert mode commands and other Helix commands ported from helix-term.
var (
	DeleteCharForward = &Action{Name: "delete_char_forward", Help: "Delete next char", Run: func(e *Editor, c Ctx) {
		e.deleteInsert(func(t text.Rope, r text.Range) (int, int) {
			pos := r.Cursor(t)
			return pos, text.NthNextGraphemeBoundary(t, pos, c.Count)
		}, true)
	}}
	DeleteWordBackward = &Action{Name: "delete_word_backward", Help: "Delete previous word", Run: func(e *Editor, c Ctx) {
		e.deleteInsert(func(t text.Rope, r text.Range) (int, int) {
			anchor := WordMove(t, r, c.Count, PrevWordStart).From()
			next := text.Range{Anchor: anchor, Head: r.Cursor(t)}
			// exclude_cursor
			if next.To() == r.To() && t.Len() != r.To() {
				next = text.Range{Anchor: next.From(), Head: text.PrevGraphemeBoundary(t, r.To())}
			}
			return next.From(), next.To()
		}, false)
	}}
	DeleteWordForward = &Action{Name: "delete_word_forward", Help: "Delete next word", Run: func(e *Editor, c Ctx) {
		e.deleteInsert(func(t text.Rope, r text.Range) (int, int) {
			return r.Cursor(t), WordMove(t, r, c.Count, NextWordEnd).To()
		}, true)
	}}
	KillToLineStart = &Action{Name: "kill_to_line_start", Help: "Delete till start of line", Run: func(e *Editor, c Ctx) {
		e.deleteInsert(func(t text.Rope, r text.Range) (int, int) {
			anchor := r.Cursor(t)
			line := t.ByteToLine(anchor)
			first := t.LineStart(line)
			switch {
			case anchor == first && line != 0:
				return t.LineEnd(line - 1), anchor
			default:
				body := t.Slice(first, t.LineEnd(line))
				if i := strings.IndexFunc(body, func(r rune) bool { return !isHelixWhitespace(r) }); i >= 0 && first+i < anchor {
					return first + i, anchor
				}
				return first, anchor
			}
		}, false)
	}}
	KillToLineEnd = &Action{Name: "kill_to_line_end", Help: "Delete till end of line", Run: func(e *Editor, c Ctx) {
		e.deleteInsert(func(t text.Rope, r text.Range) (int, int) {
			pos := r.Cursor(t)
			line := t.ByteToLine(pos)
			if end := t.LineEnd(line); pos != end {
				return pos, end
			}
			return pos, t.LineStart(min(line+1, t.LenLines()))
		}, true)
	}}
	InsertTabUnit = &Action{Name: "insert_tab", Help: "Insert tab char", Run: func(e *Editor, c Ctx) {
		t := e.text
		var edits []text.Edit
		for _, r := range e.sel.Cursors(t).Ranges {
			p := r.Cursor(t)
			edits = append(edits, text.Edit{From: p, To: p, Text: e.indent})
		}
		e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), nil)
	}}
	CommitUndoCheckpoint = &Action{Name: "commit_undo_checkpoint", Help: "Commit changes to new checkpoint", Run: func(e *Editor, c Ctx) {
		e.Commit()
	}}
	GotoLineEndNewline = &Motion{Name: "goto_line_end_newline", Help: "Goto newline at line end", Move: func(in MotionInput) (text.Range, bool) {
		t := in.Text
		return in.Range.PutCursor(t, t.LineEnd(in.Range.CursorLine(t)), in.Extend), true
	}}
	AddNewlineAbove  = &Action{Name: "add_newline_above", Help: "Add newline above", Run: func(e *Editor, c Ctx) { e.addNewline(c, true) }}
	AddNewlineBelow  = &Action{Name: "add_newline_below", Help: "Add newline below", Run: func(e *Editor, c Ctx) { e.addNewline(c, false) }}
	KeepSelections   = &Action{Name: "keep_selections", Help: "Keep selections matching regex", Run: regexPrompt("keep:", func(e *Editor, re *regexp.Regexp) { e.keepMatches(re, false) })}
	RemoveSelections = &Action{Name: "remove_selections", Help: "Remove selections matching regex", Run: regexPrompt("remove:", func(e *Editor, re *regexp.Regexp) { e.keepMatches(re, true) })}
)

// deleteInsert deletes what f gives for each range, as Helix's
// delete_by_selection_insert_mode: deleting forward keeps a forward range
// from shrinking, and deleting the last character keeps a final line break.
func (e *Editor) deleteInsert(f func(t text.Rope, r text.Range) (int, int), forward bool) {
	t := e.text
	var edits []text.Edit
	var ranges []text.Range
	atEnd := false
	for _, r := range e.sel.Ranges {
		from, to := f(t, r)
		if forward {
			if r.Head > r.Anchor {
				atEnd = atEnd || to == t.Len()
				// One grapheme further, so the range keeps its width
				// once the text before the head is gone; at the end it
				// goes past, onto the line ending added below.
				if r.Head < t.Len() {
					r.Head = text.NextGraphemeBoundary(t, r.Head)
				} else {
					r.Head++
				}
			}
			ranges = append(ranges, r)
		}
		edits = append(edits, text.Edit{From: from, To: to})
	}
	edits = mergeEdits(edits)
	if atEnd {
		edits = append(edits, text.Edit{From: t.Len(), To: t.Len(), Text: e.LineEnding()})
	}
	cs := text.NewChangeSet(t.Len(), edits)
	if !forward {
		e.Apply(cs, nil)
		return
	}
	sel := text.Selection{Ranges: ranges, Primary: e.sel.Primary}
	// The moved head may lie past the end; like Helix, keep it inside.
	n := cs.Apply(t).Len()
	sel = sel.Map(cs).Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: min(r.Anchor, n), Head: min(r.Head, n)}
	})
	e.Apply(cs, &sel)
}

// addNewline adds count empty lines above or below the lines of each
// selection.
func (e *Editor) addNewline(c Ctx, above bool) {
	t := e.text
	var edits []text.Edit
	for _, r := range e.sel.Ranges {
		start, end := r.LineRange(t)
		line := end + 1
		if above {
			line = start
		}
		pos := t.LineStart(min(line, t.LenLines()))
		if line >= t.LenLines() {
			pos = t.Len()
		}
		edits = append(edits, text.Edit{From: pos, To: pos, Text: strings.Repeat(e.LineEnding(), c.Count)})
	}
	e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), nil)
}

// keepMatches keeps the selections the pattern matches in (or, removing,
// those it does not); the first is primary, as in Helix.
func (e *Editor) keepMatches(re *regexp.Regexp, remove bool) {
	var out []text.Range
	for _, r := range e.sel.Ranges {
		if re.MatchString(r.Fragment(e.text)) != remove {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		e.Fail("no selections remaining")
		return
	}
	e.SetSelection(text.Selection{Ranges: out}.Normalize())
}
