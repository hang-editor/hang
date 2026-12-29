package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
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

type lspPresentations struct {
	b       *buffer
	version int
	enc     lsp.PositionEncodingKind
	rng     lsp.Range
	list    []lsp.ColorPresentation
	err     error
}

// presentationItem is a way to write the color, chosen in the picker.
type presentationItem struct {
	b       *buffer
	version int
	enc     lsp.PositionEncodingKind
	rng     lsp.Range
	p       lsp.ColorPresentation
}

// colorPresentations asks the server for the colors in the buffer, then
// how the one at the cursor could be written (:color-presentation).
func (m *Model) colorPresentations() tea.Cmd {
	b := m.b
	d := m.serverOfBuffer(b, hlsp.DocumentColor)
	if d == nil {
		m.fail("no language server offers colors here")
		return nil
	}
	m.syncDocuments()
	c, uri, t, v := d.srv.client, d.uri, b.ed.Text(), b.ed.Version()
	head := b.ed.Selection().PrimaryRange().Head
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		colors, err := c.Colors(ctx, uri)
		if err != nil {
			return lspPresentations{b: b, err: err}
		}
		for _, info := range colors {
			from, to := hlsp.Offset(t, info.Range.Start, c.Encoding), hlsp.Offset(t, info.Range.End, c.Encoding)
			if head < from || head > to {
				continue
			}
			list, err := c.ColorPresentations(ctx, uri, info)
			return lspPresentations{b, v, c.Encoding, info.Range, list, err}
		}
		return lspPresentations{b: b, err: errNoColor}
	}
}

var errNoColor = errors.New("no color at the cursor")

func (m *Model) lspPresentations(msg lspPresentations) {
	if msg.err != nil {
		m.fail("color: " + oneLine(msg.err.Error()))
		return
	}
	if len(msg.list) == 0 {
		m.message = "No other ways to write this color."
		return
	}
	m.picker, m.pickerKind = picker.New("Color presentations"), "color_presentations"
	m.picker.Ordered = true
	items := make([]picker.Item, len(msg.list))
	for i, p := range msg.list {
		items[i] = picker.Item{Label: p.Label, Value: presentationItem{msg.b, msg.version, msg.enc, msg.rng, p}}
	}
	m.picker.SetItems(items)
}

// applyPresentation writes the color as chosen: the presentation's edit,
// or its label over the color, and its additional edits.
func (m *Model) applyPresentation(it presentationItem) {
	if it.b.ed.Version() != it.version {
		m.fail("the text changed; color not changed")
		return
	}
	edit := lsp.TextEdit{Range: it.rng, NewText: it.p.Label}
	if it.p.TextEdit != nil {
		edit = *it.p.TextEdit
	}
	edits := append([]lsp.TextEdit{edit}, it.p.AdditionalTextEdits...)
	if err := applyTextEdits(it.b.ed, edits, it.enc); err != nil {
		m.fail("color: " + err.Error())
		return
	}
	it.b.ed.Commit()
}
