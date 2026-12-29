package app

import (
	"context"
	"sort"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// lspFormatted carries a server's formatting edits; then runs after they
// are applied (or dropped), such as the write that waited for them.
type lspFormatted struct {
	b       *buffer
	version int
	enc     lsp.PositionEncodingKind
	edits   []lsp.TextEdit
	err     error
	then    func() tea.Cmd
}

// formatter returns the document of b whose server formats it, or nil.
// auto only counts servers configured to format before writing.
func formatter(b *buffer, method string, auto bool) *document {
	for _, d := range b.docs {
		if d.open && d.srv.client != nil && d.srv.client.Supports(method) && (!auto || d.srv.cfg.AutoFormat) {
			return d
		}
	}
	return nil
}

// format asks the server to format b, or only ranges of it; then runs
// once the edits are in.
func (m *Model) format(b *buffer, d *document, ranges []text.Range, then func() tea.Cmd) tea.Cmd {
	m.syncDocuments()
	c, uri := d.srv.client, d.uri
	t, version := b.ed.Text(), b.ed.Version()
	opts := hlsp.FormatOptions(b.ed.Indent(), editor.TabWidth)
	var rngs []lsp.Range
	for _, r := range ranges {
		rngs = append(rngs, hlsp.Range(t, r.From(), r.To(), c.Encoding))
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		if rngs == nil {
			edits, err := c.Format(ctx, uri, nil, opts)
			return lspFormatted{b, version, c.Encoding, edits, err, then}
		}
		var all []lsp.TextEdit
		for i := range rngs {
			edits, err := c.Format(ctx, uri, &rngs[i], opts)
			if err != nil {
				return lspFormatted{b, version, c.Encoding, nil, err, then}
			}
			all = append(all, edits...)
		}
		return lspFormatted{b, version, c.Encoding, all, nil, then}
	}
}

func (m *Model) lspFormatted(msg lspFormatted) tea.Cmd {
	switch {
	case msg.err != nil:
		m.fail("format: " + oneLine(msg.err.Error()))
	case msg.b.ed.Version() != msg.version:
		m.fail("the text changed while formatting; not formatted")
	default:
		if err := applyTextEdits(msg.b.ed, msg.edits, msg.enc); err != nil {
			m.fail("format: " + err.Error())
		} else {
			msg.b.ed.Commit() // formatting is its own undo step
		}
	}
	if msg.then != nil {
		return msg.then()
	}
	return nil
}

// applyTextEdits applies LSP edits made to the current text; overlapping
// ones after the first are dropped.
func applyTextEdits(ed *editor.Editor, edits []lsp.TextEdit, enc lsp.PositionEncodingKind) error {
	if len(edits) == 0 {
		return nil
	}
	t := ed.Text()
	out := make([]text.Edit, 0, len(edits))
	for _, e := range edits {
		from, to := hlsp.Offset(t, e.Range.Start, enc), hlsp.Offset(t, e.Range.End, enc)
		out = append(out, text.Edit{From: from, To: max(from, to), Text: e.NewText})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].From < out[b].From })
	kept := out[:0]
	for _, e := range out {
		if len(kept) > 0 && e.From < kept[len(kept)-1].To {
			continue
		}
		kept = append(kept, e)
	}
	return ed.ApplyEdits(kept)
}

// formatCommand runs :format, or = on the selections.
func (m *Model) formatCommand(selections bool) tea.Cmd {
	method := hlsp.Formatting
	if selections {
		method = hlsp.RangeFormatting
	}
	d := formatter(m.b, method, false)
	if d == nil {
		what := "formatting"
		if selections {
			what = "range formatting"
		}
		m.fail("no language server offers " + what + " for " + m.b.name())
		return nil
	}
	var ranges []text.Range
	if selections {
		ranges = m.b.ed.Selection().Ranges
	}
	return m.format(m.b, d, ranges, nil)
}

// beforeWrite formats the buffers that a server formats before writing,
// one after another, then runs write.
func (m *Model) beforeWrite(bufs []*buffer, write func() tea.Cmd) tea.Cmd {
	for i, b := range bufs {
		if d := formatter(b, hlsp.Formatting, true); d != nil {
			rest := bufs[i+1:]
			return m.format(b, d, nil, func() tea.Cmd { return m.beforeWrite(rest, write) })
		}
	}
	return write()
}
