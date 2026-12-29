package app

import (
	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/syntax"
)

// lexed carries a lexer's result back to Update.
type lexed struct {
	h   syntax.Highlights
	err error
}

// syncHighlights moves the colors along with edits made since they were
// computed and starts a lexer for the current text, one at a time.
func (m *Model) syncHighlights() tea.Cmd {
	if m.lexer == nil {
		return nil
	}
	v := m.ed.Version()
	m.hl = m.mapHighlights(m.hl)
	if m.lexing || m.lexed == v {
		return nil
	}
	m.lexing = true
	l, src := m.lexer, m.ed.Text().String()
	return func() tea.Msg {
		h, err := syntax.Lex(l, src, v)
		return lexed{h, err}
	}
}

// mapHighlights moves h to the current version, or drops it if the editor
// no longer knows how.
func (m *Model) mapHighlights(h syntax.Highlights) syntax.Highlights {
	v := m.ed.Version()
	if h.Version == v {
		return h
	}
	if cs, ok := m.ed.ChangesSince(h.Version); ok {
		return h.Map(cs, v)
	}
	return syntax.Highlights{Version: v}
}

func (m *Model) lexedResult(r lexed) {
	m.lexing = false
	if r.err != nil {
		m.lexer = nil // the lexer is broken for this text; show it plain
		m.hl = syntax.Highlights{Version: m.ed.Version()}
		return
	}
	m.lexed = r.h.Version
	m.hl = m.mapHighlights(r.h)
}
