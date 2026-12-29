package app

import (
	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/syntax"
)

// lexed carries a lexer's result for a buffer back to Update.
type lexed struct {
	b   *buffer
	h   syntax.Highlights
	err error
}

// syncHighlights moves the shown buffer's colors along with edits made
// since they were computed and starts a lexer for its current text, one at
// a time. Buffers out of sight are lexed when shown.
func (m *Model) syncHighlights() tea.Cmd {
	b := m.b
	if b == nil || b.lexer == nil {
		return nil
	}
	v := b.ed.Version()
	b.hl = b.mapHighlights(b.hl)
	if b.lexing || b.lexed == v {
		return nil
	}
	b.lexing = true
	l, src := b.lexer, b.ed.Text().String()
	return func() tea.Msg {
		h, err := syntax.Lex(l, src, v)
		return lexed{b, h, err}
	}
}

// mapHighlights moves h to the buffer's current version, or drops it if the
// editor no longer knows how.
func (b *buffer) mapHighlights(h syntax.Highlights) syntax.Highlights {
	v := b.ed.Version()
	if h.Version == v {
		return h
	}
	if cs, ok := b.ed.ChangesSince(h.Version); ok {
		return h.Map(cs, v)
	}
	return syntax.Highlights{Version: v}
}

func (m *Model) lexedResult(r lexed) {
	b := r.b
	b.lexing = false
	if r.err != nil {
		b.lexer = nil // the lexer is broken for this text; show it plain
		b.hl = syntax.Highlights{Version: b.ed.Version()}
		return
	}
	b.lexed = r.h.Version
	b.hl = b.mapHighlights(r.h)
}
