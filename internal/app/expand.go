package app

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

type lspExpanded struct {
	b       *buffer
	version int
	base    text.Rope
	enc     lsp.PositionEncodingKind
	chains  [][]lsp.Range
	err     error
}

// expandSelection grows the selections with the server's selection
// ranges, or through brackets and quotes when no server offers them.
func (m *Model) expandSelection() tea.Cmd {
	var d *document
	for _, doc := range m.b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.SelectionRange) {
			d = doc
			break
		}
	}
	if d == nil {
		m.b.ed.ExpandByBrackets()
		return nil
	}
	m.syncDocuments()
	b, c, uri := m.b, d.srv.client, d.uri
	t, version := b.ed.Text(), b.ed.Version()
	var positions []lsp.Position
	for _, r := range b.ed.Selection().Ranges {
		positions = append(positions, hlsp.Position(t, r.From(), c.Encoding))
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		chains, err := c.SelectionRanges(ctx, uri, positions)
		return lspExpanded{b, version, t, c.Encoding, chains, err}
	}
}

// lspExpanded selects, for each selection, the smallest server range
// that strictly contains it; one without such a range stays.
func (m *Model) lspExpanded(msg lspExpanded) {
	ed := msg.b.ed
	switch {
	case msg.b != m.b || msg.version != ed.Version():
		return
	case msg.err != nil:
		m.fail("selection ranges: " + oneLine(msg.err.Error()))
		return
	}
	sel := ed.Selection()
	if len(msg.chains) != len(sel.Ranges) {
		return
	}
	sel.Ranges = append([]text.Range(nil), sel.Ranges...)
	for i, r := range sel.Ranges {
		for _, c := range msg.chains[i] {
			from := hlsp.Offset(msg.base, c.Start, msg.enc)
			to := hlsp.Offset(msg.base, c.End, msg.enc)
			if from <= r.From() && r.To() <= to && to-from > r.To()-r.From() {
				if r.Head < r.Anchor {
					sel.Ranges[i] = text.Range{Anchor: to, Head: from}
				} else {
					sel.Ranges[i] = text.Range{Anchor: from, Head: to}
				}
				break
			}
		}
	}
	ed.ExpandTo(sel)
}
