package app

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// lspContent is the text of a document a language server provides.
type lspContent struct {
	loc     hlsp.Location
	enc     lsp.PositionEncodingKind
	text    string
	err     error
	refresh bool // the server said it changed: update the buffer in place
}

// bufferOfURI returns the open buffer of a server-provided document.
func (m *Model) bufferOfURI(uri string) *buffer {
	for _, b := range m.bufs {
		if b.uri == uri {
			return b
		}
	}
	return nil
}

// contentClient returns a running server that provides uri's document.
func (m *Model) contentClient(uri string) *hlsp.Client {
	for _, srv := range m.servers {
		if srv.client != nil && srv.client.ProvidesContent(uri) {
			return srv.client
		}
	}
	return nil
}

// fetchContent asks a server for a document that is not a file, then
// shows it at l (workspace/textDocumentContent).
func (m *Model) fetchContent(l hlsp.Location, enc lsp.PositionEncodingKind) tea.Cmd {
	c := m.contentClient(l.URI)
	if c == nil {
		m.fail("cannot open " + l.URI)
		return nil
	}
	return contentRequest(c, l, enc, false)
}

func contentRequest(c *hlsp.Client, l hlsp.Location, enc lsp.PositionEncodingKind, refresh bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		s, err := c.Content(ctx, l.URI)
		return lspContent{l, enc, s, err, refresh}
	}
}

func (m *Model) lspContent(msg lspContent) {
	if msg.err != nil {
		m.fail("open " + msg.loc.URI + ": " + oneLine(msg.err.Error()))
		return
	}
	b := m.bufferOfURI(msg.loc.URI)
	if msg.refresh {
		if b != nil && !b.ed.Modified(b.saved) {
			b.ed.Commit()
			if old := b.ed.Text().String(); old != msg.text {
				from, to, insert := differing(old, msg.text)
				if err := b.ed.ApplyEdits([]text.Edit{{From: from, To: to, Text: insert}}); err != nil {
					m.fail(err.Error())
					return
				}
				b.ed.Commit()
			}
			b.saved = b.ed.Revision()
		}
		return
	}
	if b == nil {
		b = m.addBuffer("", msg.text)
		b.uri = msg.loc.URI
	}
	m.showAt(b, msg.loc, msg.enc)
}

// refreshContent asks again for a provided document the server says
// changed, keeping the buffer's edits if it has any.
func (m *Model) refreshContent(ev hlsp.ContentRefresh) tea.Cmd {
	if m.bufferOfURI(ev.URI) == nil {
		return nil
	}
	return contentRequest(ev.Client, hlsp.Location{URI: ev.URI}, ev.Client.Encoding, true)
}
