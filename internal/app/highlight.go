package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
)

// lexed carries a lexer's result for a buffer back to Update.
type lexed struct {
	b        *buffer
	h        syntax.Highlights
	from, to int  // the part of the text lexed
	whole    bool // all of it
	err      error
}

// wholeLexLimit is the size up to which a text is lexed whole. Larger
// texts are lexed around the lines shown (lexMargin lines on either side),
// starting at a line start as if that began the text: a comment or string
// opened further above may be colored wrongly there. Lexing a whole
// 20,000-line file takes about a second.
const (
	wholeLexLimit = 256 << 10
	lexMargin     = 1000
)

// syncHighlights moves the shown buffer's colors along with edits made
// since they were computed and starts a lexer for its current text, one at
// a time. Buffers out of sight are lexed when shown.
func (m *Model) syncHighlights() tea.Cmd { return m.syncHighlightsOf(m.b) }

// syncHighlightsOf highlights b, which need not be the buffer shown, as
// the agent's pane.
func (m *Model) syncHighlightsOf(b *buffer) tea.Cmd {
	if b == nil || b.lexer == nil {
		return nil
	}
	v := b.ed.Version()
	b.hl = b.mapHighlights(b.hl)
	if b.lexing {
		return nil
	}
	t := b.ed.Text()
	from, to := 0, t.Len()
	if t.Len() > wholeLexLimit && m.win != nil && m.win.b == b {
		top, bottom := m.win.top, min(m.win.top+m.textHeight(), t.LenLines()-1)
		if b.lexed == v && t.LineStart(top) >= b.lexFrom && t.LineStart(bottom+1) <= b.lexTo {
			return nil // the lines shown are lexed
		}
		from, to = t.LineStart(max(top-lexMargin, 0)), t.LineStart(min(bottom+lexMargin, t.LenLines()-1)+1)
	} else if b.lexed == v {
		return nil
	}
	b.lexing = true
	l, src, whole := b.lexer, t.Slice(from, to), from == 0 && to == t.Len()
	return func() tea.Msg {
		h, err := syntax.LexAt(l, src, from, v)
		return lexed{b, h, from, to, whole, err}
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
	if r.whole {
		b.lexFrom, b.lexTo = r.from, r.to
		b.hl = b.mapHighlights(r.h)
		return
	}
	// A part: its colors replace that part of the current ones, both moved
	// to the current version.
	from, to := r.from, r.to
	if cs, ok := b.ed.ChangesSince(r.h.Version); ok && r.h.Version != b.ed.Version() {
		from, to = cs.MapPos(from, text.After), cs.MapPos(to, text.Before)
	}
	b.lexFrom, b.lexTo = from, to
	b.hl = b.mapHighlights(b.hl).Replace(from, to, b.mapHighlights(r.h))
}
