package app

import (
	"unicode/utf8"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// snippet is an inserted snippet whose tabstops tab and shift+tab visit
// in insert mode. It ends at its last stop, on leaving insert mode, or
// when the cursor leaves its stops.
type snippet struct {
	b *buffer
	// version is the editor version the stops are in.
	version int
	stops   [][]hlsp.Span
	at      int
	// placeholder is set while the current stop's text is selected, so
	// typing replaces it.
	placeholder bool
}

// startSnippet begins a session for a snippet expanded at base, and
// enters its first stop.
func (m *Model) startSnippet(b *buffer, base int, stops [][]hlsp.Span) {
	moved := make([][]hlsp.Span, len(stops))
	for i, st := range stops {
		for _, s := range st {
			moved[i] = append(moved[i], hlsp.Span{From: base + s.From, To: base + s.To})
		}
	}
	m.snip = &snippet{b: b, version: b.ed.Version(), stops: moved}
	m.enterStop(0)
}

// current returns the stops mapped to the current text, or false when
// the edits since cannot be followed.
func (s *snippet) current() ([][]hlsp.Span, bool) {
	ed := s.b.ed
	if ed.Version() == s.version {
		return s.stops, true
	}
	cs, ok := ed.ChangesSince(s.version)
	if !ok {
		return nil, false
	}
	out := make([][]hlsp.Span, len(s.stops))
	for i, st := range s.stops {
		for _, sp := range st {
			// Typing at either end of a stop grows it.
			out[i] = append(out[i], hlsp.Span{From: cs.MapPos(sp.From, text.Before), To: cs.MapPos(sp.To, text.After)})
		}
	}
	s.stops, s.version = out, ed.Version()
	return out, true
}

// enterStop selects stop i: its text, or a cursor where it is empty. The
// last stop ends the session.
func (m *Model) enterStop(i int) {
	s := m.snip
	stops, ok := s.current()
	if !ok || i < 0 || i >= len(stops) {
		m.snip = nil
		return
	}
	s.at = i
	ed := s.b.ed
	t := ed.Text()
	sel := ed.Selection()
	shape := sel.Ranges[sel.Primary]
	var ranges []text.Range
	s.placeholder = false
	for _, sp := range stops[i] {
		if sp.From < sp.To {
			ranges = append(ranges, text.Range{Anchor: sp.From, Head: sp.To})
			s.placeholder = true
		} else {
			// A cursor of the shape insert mode gave the range.
			delta := sp.From - shape.Cursor(t)
			ranges = append(ranges, text.Range{Anchor: clamp(shape.Anchor+delta, 0, t.Len()), Head: clamp(shape.Head+delta, 0, t.Len())})
		}
	}
	ed.SetSelection(text.Selection{Ranges: ranges}.EnsureInvariants(t))
	if i == len(stops)-1 {
		m.snip = nil
	}
}

// snippetKey handles a key in insert mode while a snippet is active: tab
// and shift+tab move between stops, and the first key that types or
// deletes replaces a selected placeholder. It returns true when it used
// the key up.
func (m *Model) snippetKey(k string) bool {
	s := m.snip
	if s.b != m.b || !m.b.ed.Mode().Insert {
		m.snip = nil
		return false
	}
	switch k {
	case "tab":
		m.enterStop(s.at + 1)
		return true
	case "shift+tab":
		if s.at > 0 {
			m.enterStop(s.at - 1)
		}
		return true
	}
	if !s.placeholder {
		return false
	}
	s.placeholder = false
	typed := k == "space" || utf8.RuneCountInString(k) == 1
	if !typed && k != "backspace" && k != "delete" {
		return false
	}
	// Delete the placeholder at every place of the stop and leave cursors
	// there; a typed key then goes in, a deleting key is used up.
	stops, ok := s.current()
	if !ok {
		m.snip = nil
		return false
	}
	ed := s.b.ed
	var edits []text.Edit
	for _, sp := range stops[s.at] {
		edits = append(edits, text.Edit{From: sp.From, To: sp.To})
	}
	if err := ed.ApplyEdits(edits); err != nil {
		m.snip = nil
		return false
	}
	m.enterStop(s.at) // cursors on the now empty stop
	return !typed
}
