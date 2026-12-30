package editor

import (
	"unicode"
	"unicode/utf8"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// autoPairs are the pairs typing completes, as Helix's default: an
// opener types its closer too, and a closer types over itself.
var autoPairs = []struct{ open, close rune }{
	{'(', ')'}, {'{', '}'}, {'[', ']'}, {'\'', '\''}, {'"', '"'}, {'`', '`'},
}

// autoPairOf returns the pair ch opens or closes.
func autoPairOf(ch rune) (open, close rune, ok bool) {
	for _, p := range autoPairs {
		if p.open == ch || p.close == ch {
			return p.open, p.close, true
		}
	}
	return 0, 0, false
}

// runeAt is the character at pos, false at the end.
func runeAt(t text.Rope, pos int) (rune, bool) {
	if pos >= t.Len() {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(t.Slice(pos, min(pos+utf8.UTFMax, t.Len())))
	return r, true
}

// runeBefore is the character before pos, false at the start.
func runeBefore(t text.Rope, pos int) (rune, bool) {
	if pos == 0 {
		return 0, false
	}
	r, _ := utf8.DecodeLastRuneInString(t.Slice(max(pos-utf8.UTFMax, 0), pos))
	return r, true
}

func notAlnum(r rune, ok bool) bool {
	return !ok || !(unicode.IsLetter(r) || unicode.IsDigit(r))
}

// typePair types ch at every cursor as Helix's auto_pairs hook does, and
// reports false when ch is no pair character. An opener types the pair
// unless a letter or digit follows (for quotes, or precedes); a closer,
// or a quote, before the same character moves over it.
func (e *Editor) typePair(ch rune) bool {
	open, close, ok := autoPairOf(ch)
	if !ok || !e.shared.AutoPairs {
		return false
	}
	same := open == close
	t := e.text
	edits := make([]text.Edit, 0, len(e.sel.Ranges))
	ranges := make([]text.Range, 0, len(e.sel.Ranges))
	offset := 0
	for _, r := range e.sel.Ranges {
		cursor := r.Cursor(t)
		next, hasNext := runeAt(t, cursor)
		prev, hasPrev := runeBefore(t, cursor)
		shouldClose := notAlnum(next, hasNext) && (!same || notAlnum(prev, hasPrev))
		var insert string
		switch {
		case (same || ch == close) && hasNext && next == ch:
			// move over it
		case ch == close && !same:
			insert = string(close)
		case hasNext && !shouldClose:
			insert = string(ch)
		default:
			insert = string(open) + string(close)
		}
		if insert != "" {
			edits = append(edits, text.Edit{From: cursor, To: cursor, Text: insert})
		}
		ranges = append(ranges, nextRange(t, r, offset, len(insert)))
		offset += len(insert)
	}
	sel := text.Selection{Ranges: ranges, Primary: e.sel.Primary}
	e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), &sel)
	return true
}

// nextRange is where a range goes after typing at its cursor: Helix's
// get_next_range, for insertions of 0 (moving over), 1 or 2 characters,
// offset by what earlier ranges inserted. The cursor ends after an
// opener, before its closer.
func nextRange(t text.Rope, r text.Range, offset, inserted int) text.Range {
	if r.Anchor == t.Len() && r.Head == t.Len() {
		return text.Range{Anchor: r.Anchor + offset + 1, Head: r.Head + offset + 1}
	}
	single := text.NextGraphemeBoundary(t, r.From()) == r.To() && r.To() > r.From()
	backward := r.Head < r.Anchor
	switch inserted {
	case 0:
		anchor := r.Anchor + offset
		if single {
			anchor = text.NextGraphemeBoundary(t, r.Anchor) + offset
		}
		return text.Range{Anchor: anchor, Head: text.NextGraphemeBoundary(t, r.Head) + offset}
	case 1:
		anchor := r.Anchor + offset
		if single || backward {
			anchor++
		}
		return text.Range{Anchor: anchor, Head: r.Head + offset + 1}
	}
	var head int
	if r.Head == 0 || backward {
		head = r.Head + offset + 1
	} else {
		head = text.PrevGraphemeBoundary(t, r.Head) + offset + inserted
	}
	var anchor int
	switch {
	case r.Len() == 0:
		anchor = head
	case single && !backward:
		anchor = head - 1
	case single && backward:
		anchor = head + 1
	case !backward:
		anchor = r.Anchor + offset
	default:
		anchor = r.Anchor + offset + inserted
	}
	return text.Range{Anchor: anchor, Head: head}
}

// deletesPair reports whether backspace at pos deletes an empty pair: the
// cursor is a single character, an opener before it and its closer under
// it.
func (e *Editor) deletesPair(r text.Range, pos int) bool {
	if !e.shared.AutoPairs {
		return false
	}
	t := e.text
	if text.NextGraphemeBoundary(t, r.From()) != r.To() || r.To() == r.From() {
		return false
	}
	prev, ok1 := runeBefore(t, pos)
	next, ok2 := runeAt(t, pos)
	if !ok1 || !ok2 {
		return false
	}
	open, close, ok := autoPairOf(prev)
	return ok && open == prev && close == next
}
