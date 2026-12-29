package app

import (
	"context"
	"regexp"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// linked are ranges that change together while typing, such as the names
// of an opening and a closing tag (textDocument/linkedEditingRange).
type linked struct {
	b       *buffer
	version int // the editor version the ranges are in
	ranges  []text.Range
	pattern *regexp.Regexp // what the text must stay, or nil
}

type lspLinked struct {
	b       *buffer
	version int
	base    text.Rope
	enc     lsp.PositionEncodingKind
	ranges  []lsp.Range
	pattern string
	err     error
}

// linkedAfterKey asks for linked ranges when insert mode starts and
// mirrors changes into them while it lasts.
func (m *Model) linkedAfterKey(wasInsert bool, before int) tea.Cmd {
	ed := m.b.ed
	switch {
	case !ed.Mode().Insert:
		m.linked = nil
		return nil
	case !wasInsert:
		m.linked = nil
		return m.askLinked()
	case ed.Version() != before:
		m.mirror()
	}
	return nil
}

func (m *Model) askLinked() tea.Cmd {
	d := m.serverFor(hlsp.LinkedEditingRange)
	if d == nil {
		return nil
	}
	m.syncDocuments()
	b, c, uri := m.b, d.srv.client, d.uri
	t, v := b.ed.Text(), b.ed.Version()
	pos := hlsp.Position(t, b.ed.Selection().PrimaryRange().Cursor(t), c.Encoding)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		ranges, pattern, err := c.LinkedRanges(ctx, uri, pos)
		return lspLinked{b, v, t, c.Encoding, ranges, pattern, err}
	}
}

func (m *Model) lspLinked(msg lspLinked) {
	if msg.err != nil || len(msg.ranges) < 2 || msg.b != m.b || !m.b.ed.Mode().Insert {
		return
	}
	l := &linked{b: msg.b, version: msg.version}
	for _, r := range msg.ranges {
		from, to := hlsp.Offset(msg.base, r.Start, msg.enc), hlsp.Offset(msg.base, r.End, msg.enc)
		l.ranges = append(l.ranges, text.Range{Anchor: from, Head: to})
	}
	if msg.pattern != "" {
		l.pattern, _ = regexp.Compile("^(?:" + msg.pattern + ")$") // a pattern Go cannot read is ignored
	}
	m.linked = l
	m.mirror() // what was typed meanwhile
}

// remap moves the ranges along with the edits since they were placed: a
// range grows with text typed at either of its ends.
func (l *linked) remap() bool {
	ed := l.b.ed
	if l.version == ed.Version() {
		return true
	}
	cs, ok := ed.ChangesSince(l.version)
	if !ok {
		return false
	}
	for i, r := range l.ranges {
		l.ranges[i] = text.Range{Anchor: cs.MapPos(r.From(), text.Before), Head: cs.MapPos(r.To(), text.After)}
	}
	l.version = ed.Version()
	return true
}

// mirror copies the text of the range at the cursor into the others. It
// stops when the cursor leaves the ranges or the text stops matching the
// server's pattern.
func (m *Model) mirror() {
	l := m.linked
	if l == nil || l.b != m.b {
		return
	}
	if !l.remap() {
		m.linked = nil
		return
	}
	ed := l.b.ed
	t := ed.Text()
	cur := ed.Selection().PrimaryRange().Cursor(t)
	at := -1
	for i, r := range l.ranges {
		if r.From() <= cur && cur <= r.To() {
			at = i
			break
		}
	}
	if at < 0 {
		m.linked = nil
		return
	}
	s := t.Slice(l.ranges[at].From(), l.ranges[at].To())
	if l.pattern != nil && !l.pattern.MatchString(s) {
		m.linked = nil
		return
	}
	var edits []text.Edit
	for i, r := range l.ranges {
		if i != at && t.Slice(r.From(), r.To()) != s {
			edits = append(edits, text.Edit{From: r.From(), To: r.To(), Text: s})
		}
	}
	if len(edits) == 0 {
		return
	}
	if err := ed.ApplyEdits(edits); err != nil {
		m.linked = nil
		return
	}
	if !l.remap() {
		m.linked = nil
	}
}
