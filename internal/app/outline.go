package app

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

type lspOutline struct {
	b       *buffer
	version int
	base    text.Rope
	enc     lsp.PositionEncodingKind
	symbols []hlsp.Symbol
	err     error
}

// outlineKinds sorts symbol kinds into functions and types.
var outlineKinds = map[lsp.SymbolKind]string{
	6: "function", 9: "function", 12: "function", // method, constructor, function
	5: "type", 10: "type", 11: "type", 23: "type", // class, enum, interface, struct
}

// syncOutline asks for the shown buffer's document symbols after edits,
// one request at a time, for the f and t text objects and jumps.
func (m *Model) syncOutline() tea.Cmd {
	b := m.b
	if b == nil {
		return nil
	}
	v := b.ed.Version()
	if b.outlineBusy || b.outlineAsked == v {
		return nil
	}
	var d *document
	for _, doc := range b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.DocumentSymbol) {
			d = doc
			break
		}
	}
	if d == nil {
		return nil
	}
	m.syncDocuments()
	b.outlineBusy, b.outlineAsked = true, v
	c, uri, t := d.srv.client, d.uri, b.ed.Text()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		syms, err := c.DocumentSymbols(ctx, uri)
		return lspOutline{b, v, t, c.Encoding, syms, err}
	}
}

func (m *Model) lspOutline(msg lspOutline) {
	msg.b.outlineBusy = false
	if msg.err != nil {
		return
	}
	var spans []editor.SymbolSpan
	for _, s := range msg.symbols {
		kind, ok := outlineKinds[s.Kind]
		if !ok {
			continue
		}
		spans = append(spans, editor.SymbolSpan{Kind: kind, Name: s.Name,
			From:    hlsp.Offset(msg.base, s.Range.Start, msg.enc),
			To:      hlsp.Offset(msg.base, s.Range.End, msg.enc),
			NameEnd: hlsp.Offset(msg.base, s.Location.Range.End, msg.enc)})
	}
	msg.b.ed.SetSymbols(msg.version, spans)
}
