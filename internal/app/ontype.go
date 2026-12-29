package app

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/keys"
	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
)

type lspOnType struct {
	b       *buffer
	version int
	enc     lsp.PositionEncodingKind
	edits   []lsp.TextEdit
	err     error
}

// formatOnType asks the server to format after one of its trigger
// characters was typed in insert mode (textDocument/onTypeFormatting).
func (m *Model) formatOnType(k string, before int) tea.Cmd {
	b := m.b
	if !b.ed.Mode().Insert || b.ed.Version() == before {
		return nil
	}
	ch := keys.KeyText(k)
	if ch == "" {
		return nil
	}
	var d *document
	for _, doc := range b.docs {
		if doc.open && doc.srv.client != nil && slices.Contains(doc.srv.client.OnTypeTriggers(), ch) {
			d = doc
			break
		}
	}
	if d == nil {
		return nil
	}
	m.syncDocuments()
	c, uri, v := d.srv.client, d.uri, b.ed.Version()
	t := b.ed.Text()
	pos := hlsp.Position(t, b.ed.Selection().PrimaryRange().Cursor(t), c.Encoding)
	opts := hlsp.FormatOptions(b.ed.Indent(), editor.TabWidth)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		edits, err := c.FormatOnType(ctx, uri, pos, ch, opts)
		return lspOnType{b, v, c.Encoding, edits, err}
	}
}

// lspOnType applies the edits when nothing was typed since; they join the
// insert's undo step.
func (m *Model) lspOnType(msg lspOnType) {
	if msg.err != nil || len(msg.edits) == 0 || msg.b.ed.Version() != msg.version {
		return
	}
	if err := applyTextEdits(msg.b.ed, msg.edits, msg.enc); err != nil {
		m.fail("format on type: " + err.Error())
	}
}
