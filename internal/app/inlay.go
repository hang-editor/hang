package app

import (
	"context"
	"sort"

	tea "charm.land/bubbletea/v2"
	"github.com/rivo/uniseg"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// hint is an inlay hint at a byte offset, its label padded as the server
// asked.
type hint struct {
	at    int
	label string
	color string // a swatch's color, as #rrggbb; "" for an inlay hint
}

// hints are a buffer's inlay hints for one version of its text.
type hints struct {
	version int
	list    []hint // by offset
}

type lspHints struct {
	b       *buffer
	version int
	base    text.Rope
	enc     lsp.PositionEncodingKind
	hints   []hlsp.Hint
	err     error
}

// mapHints moves hints along with the edits since they were asked for.
// A hint inside replaced text goes away.
func (b *buffer) mapHints(h hints) hints {
	v := b.ed.Version()
	if h.version == v {
		return h
	}
	cs, ok := b.ed.ChangesSince(h.version)
	if !ok {
		return hints{version: v}
	}
	out := make([]hint, 0, len(h.list))
	for _, x := range h.list {
		before, after := cs.MapPos(x.at, text.Before), cs.MapPos(x.at, text.After)
		if before == after {
			x.at = before
			out = append(out, x)
		}
	}
	return hints{version: v, list: out}
}

// in returns the hints from from up to and including to.
func (h hints) in(from, to int) []hint {
	i := sort.Search(len(h.list), func(i int) bool { return h.list[i].at >= from })
	j := i
	for j < len(h.list) && h.list[j].at <= to {
		j++
	}
	return h.list[i:j]
}

// hintWidth is the width of the hints drawn on a line before pos, which
// starts at from.
func (m *Model) hintWidth(b *buffer, from, pos int) int {
	w := 0
	for _, h := range m.lineHints(b, from, pos) {
		w += uniseg.StringWidth(h.label)
	}
	return w
}

// syncHints asks the shown buffer's server for inlay hints after edits,
// one request at a time.
func (m *Model) syncHints() tea.Cmd {
	b := m.b
	if b == nil {
		return nil
	}
	b.hints = b.mapHints(b.hints)
	v := b.ed.Version()
	if !m.inlayHints || b.hintsBusy || b.hintsAsked == v {
		return nil
	}
	var d *document
	for _, doc := range b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.InlayHint) {
			d = doc
			break
		}
	}
	if d == nil {
		return nil
	}
	m.syncDocuments()
	b.hintsBusy, b.hintsAsked = true, v
	c, uri, t := d.srv.client, d.uri, b.ed.Text()
	end := hlsp.Position(t, t.Len(), c.Encoding)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		list, err := c.InlayHints(ctx, uri, lsp.Range{End: end})
		return lspHints{b, v, t, c.Encoding, list, err}
	}
}

func (m *Model) lspHints(msg lspHints) {
	b := msg.b
	b.hintsBusy = false
	if msg.err != nil {
		return // keep the old hints; the next edit asks again
	}
	list := make([]hint, 0, len(msg.hints))
	for _, h := range msg.hints {
		label := h.Label
		if h.PadLeft {
			label = " " + label
		}
		if h.PadRight {
			label += " "
		}
		if label != "" {
			list = append(list, hint{at: hlsp.Offset(msg.base, h.Position, msg.enc), label: label})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].at < list[j].at })
	b.hints = b.mapHints(hints{version: msg.version, list: list})
	if m.win != nil && m.win.b == b {
		m.scroll() // hints may push the cursor past the edge
	}
}

// lineHints are the inlay hints (when shown) and color swatches from
// from up to and including to, by offset; at one offset swatches come
// first.
func (m *Model) lineHints(b *buffer, from, to int) []hint {
	var hs []hint
	if m.inlayHints {
		hs = b.hints.in(from, to)
	}
	sw := b.swatches.in(from, to)
	if len(sw) == 0 {
		return hs
	}
	out := make([]hint, 0, len(hs)+len(sw))
	for len(hs) > 0 || len(sw) > 0 {
		if len(hs) == 0 || len(sw) > 0 && sw[0].at <= hs[0].at {
			out, sw = append(out, sw[0]), sw[1:]
		} else {
			out, hs = append(out, hs[0]), hs[1:]
		}
	}
	return out
}
