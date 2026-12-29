package app

import (
	"context"
	"fmt"
	"math"
	"sort"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// swatch is what is drawn before a color the server found.
const swatch = "■ "

type lspColors struct {
	b       *buffer
	version int
	base    text.Rope
	enc     lsp.PositionEncodingKind
	colors  []lsp.ColorInformation
	err     error
}

// syncColors asks the shown buffer's server for the colors in it after
// edits, one request at a time (textDocument/documentColor).
func (m *Model) syncColors() tea.Cmd {
	b := m.b
	if b == nil {
		return nil
	}
	b.swatches = b.mapHints(b.swatches)
	v := b.ed.Version()
	if b.colorsBusy || b.colorsAsked == v {
		return nil
	}
	d := m.serverOfBuffer(b, hlsp.DocumentColor)
	if d == nil {
		return nil
	}
	m.syncDocuments()
	b.colorsBusy, b.colorsAsked = true, v
	c, uri, t := d.srv.client, d.uri, b.ed.Text()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		colors, err := c.Colors(ctx, uri)
		return lspColors{b, v, t, c.Encoding, colors, err}
	}
}

func (m *Model) lspColors(msg lspColors) {
	b := msg.b
	b.colorsBusy = false
	if msg.err != nil {
		return
	}
	list := make([]hint, 0, len(msg.colors))
	for _, c := range msg.colors {
		list = append(list, hint{at: hlsp.Offset(msg.base, c.Range.Start, msg.enc), label: swatch, color: hexColor(c.Color)})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].at < list[j].at })
	b.swatches = b.mapHints(hints{version: msg.version, list: list})
	if m.win != nil && m.win.b == b {
		m.scroll()
	}
}

// hexColor writes an LSP color (channels from 0 to 1) as #rrggbb.
func hexColor(c lsp.Color) string {
	ch := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", ch(c.Red), ch(c.Green), ch(c.Blue))
}
