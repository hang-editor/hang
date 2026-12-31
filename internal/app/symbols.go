package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/editor"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/ui/picker"
)

type lspSymbols struct {
	seq     int
	kind    string
	client  *hlsp.Client
	symbols []hlsp.Symbol
	err     error
}

// farDiagnostics are what a server reported for a file no buffer shows.
type farDiagnostics struct {
	client *hlsp.Client
	items  []lsp.Diagnostic
}

// lspPicker opens the symbol and diagnostic pickers.
func (m *Model) lspPicker(kind string) tea.Cmd {
	switch kind {
	case "symbols":
		d := m.serverFor(hlsp.DocumentSymbol)
		if d == nil {
			m.fail("no language server offers document symbols for " + m.b.name())
			return nil
		}
		m.picker, m.pickerKind = picker.New("Symbols"), kind
		m.picker.Loading, m.picker.Ordered = true, true
		return m.symbolsRequest(kind, d.srv.client, d.uri, "")
	case "workspace_symbols":
		d := m.serverFor(hlsp.WorkspaceSymbol)
		if d == nil {
			m.fail("no language server offers workspace symbols for " + m.b.name())
			return nil
		}
		m.picker, m.pickerKind = picker.New("Workspace symbols"), kind
		m.picker.Loading, m.picker.Ordered = true, true
		m.symbolClient, m.symbolQuery = d.srv.client, ""
		return m.symbolsRequest(kind, d.srv.client, "", "")
	case "diagnostics", "workspace_diagnostics":
		title := "Diagnostics"
		if kind == "workspace_diagnostics" {
			title = "Workspace diagnostics"
		}
		m.picker, m.pickerKind = picker.New(title), kind
		m.picker.Ordered = true
		m.picker.SetItems(m.diagnosticItems(kind == "workspace_diagnostics"))
		if kind == "workspace_diagnostics" {
			return m.pullWorkspace()
		}
	}
	return nil
}

func (m *Model) symbolsRequest(kind string, c *hlsp.Client, uri, query string) tea.Cmd {
	m.syncDocuments()
	m.symbolSeq++
	seq := m.symbolSeq
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		var syms []hlsp.Symbol
		var err error
		if kind == "symbols" {
			syms, err = c.DocumentSymbols(ctx, uri)
		} else {
			syms, err = c.WorkspaceSymbols(ctx, query)
		}
		return lspSymbols{seq, kind, c, syms, err}
	}
}

func (m *Model) lspSymbols(msg lspSymbols) {
	if msg.seq != m.symbolSeq || m.picker == nil || m.pickerKind != msg.kind {
		return
	}
	if msg.err != nil {
		m.picker = nil
		m.fail("symbols: " + oneLine(msg.err.Error()))
		return
	}
	items := make([]picker.Item, 0, len(msg.symbols))
	rows := make([][]string, 0, len(msg.symbols))
	displayPath := displayPaths()
	for _, s := range msg.symbols {
		row := []string{s.Name, hlsp.KindName(s.Kind), s.Container}
		if msg.kind == "workspace_symbols" {
			row = append(row, displayPath(hlsp.Path(s.Location.URI)))
		}
		rows = append(rows, row)
		var v any = locationItem{s.Location, msg.client.Encoding}
		if s.Unresolved {
			v = unresolvedSymbol{s, msg.client}
		}
		items = append(items, picker.Item{Value: v, Depth: s.Depth})
	}
	for i, label := range picker.Columns(rows) {
		items[i].Label = label
	}
	nested := false
	for _, s := range msg.symbols {
		nested = nested || s.Depth > 0
	}
	if msg.kind == "symbols" && nested {
		// A tree, opened at the innermost symbol around the cursor.
		m.picker.Tree = true
		m.picker.SetItems(items)
		if i := m.symbolAtCursor(msg.symbols, msg.client); i >= 0 {
			m.picker.Reveal(i)
		}
		return
	}
	m.picker.SetItems(items)
}

// symbolAtCursor is the index of the innermost symbol whose range holds
// the shown buffer's cursor, or -1.
func (m *Model) symbolAtCursor(syms []hlsp.Symbol, c *hlsp.Client) int {
	t := m.b.ed.Text()
	pos := m.b.ed.Selection().PrimaryRange().Cursor(t)
	best := -1
	for i, s := range syms {
		from, to := hlsp.Offset(t, s.Range.Start, c.Encoding), hlsp.Offset(t, s.Range.End, c.Encoding)
		if from <= pos && pos <= to && (best < 0 || s.Depth > syms[best].Depth) {
			best = i
		}
	}
	return best
}

// workspaceSymbolQuery asks the server again when the query changed: it
// searches the whole workspace, so the picker filters its answer only.
func (m *Model) workspaceSymbolQuery() tea.Cmd {
	if m.picker == nil || m.pickerKind != "workspace_symbols" || m.picker.Query() == m.symbolQuery || m.symbolClient == nil {
		return nil
	}
	m.symbolQuery = m.picker.Query()
	return m.symbolsRequest("workspace_symbols", m.symbolClient, "", strings.Join(strings.Fields(m.symbolQuery), " "))
}

var severityNames = map[editor.Severity]string{
	editor.SeverityError: "error", editor.SeverityWarning: "warning", editor.SeverityInfo: "info", editor.SeverityHint: "hint",
}

// diagnosticItems lists the shown buffer's diagnostics, or those of every
// buffer and of files that are not open.
func (m *Model) diagnosticItems(workspace bool) []picker.Item {
	var items []picker.Item
	displayPath := displayPaths()
	add := func(b *buffer) {
		t := b.ed.Text()
		shown, uri := displayPath(b.path), hlsp.URI(b.path)
		for _, d := range b.ed.Diagnostics() {
			line := t.ByteToLine(d.From)
			col := d.From - t.LineStart(line)
			label := fmt.Sprintf("%s:%d:%d  %s  %s", shown, line+1, col+1, severityNames[d.Severity], oneLine(d.Message))
			loc := hlsp.Location{URI: uri, Range: hlsp.Range(t, d.From, d.To, lsp.UTF8)}
			items = append(items, picker.Item{Label: label, Value: locationItem{loc, lsp.UTF8}})
		}
	}
	if !workspace {
		add(m.b)
		return items
	}
	bufs := append([]*buffer(nil), m.bufs...)
	sort.SliceStable(bufs, func(a, b int) bool { return bufs[a].path < bufs[b].path })
	for _, b := range bufs {
		if b.path != "" {
			add(b)
		}
	}
	uris := make([]string, 0, len(m.farDiags))
	for u := range m.farDiags {
		uris = append(uris, u)
	}
	sort.Strings(uris)
	for _, u := range uris {
		path := hlsp.Path(u)
		if m.bufferOf(path) != nil {
			continue
		}
		fd := m.farDiags[u]
		for _, d := range fd.items {
			sev := editor.Severity(d.Severity)
			if sev == 0 {
				sev = editor.SeverityError
			}
			msg := ""
			if d.Message.String != nil {
				msg = *d.Message.String
			} else if d.Message.MarkupContent != nil {
				msg = d.Message.MarkupContent.Value
			}
			label := fmt.Sprintf("%s:%d:%d  %s  %s", displayPath(path), d.Range.Start.Line+1, d.Range.Start.Character+1, severityNames[sev], oneLine(msg))
			items = append(items, picker.Item{Label: label, Value: locationItem{hlsp.Location{URI: u, Range: d.Range}, fd.client.Encoding}})
		}
	}
	return items
}

// unresolvedSymbol is a workspace symbol whose range the server gives
// when it is chosen (workspaceSymbol/resolve).
type unresolvedSymbol struct {
	sym    hlsp.Symbol
	client *hlsp.Client
}

type lspResolvedSymbol struct {
	loc hlsp.Location
	enc lsp.PositionEncodingKind
	err error
}

// resolveSymbol asks for a chosen symbol's range, then jumps there; the
// start of its file when the server cannot say.
func (m *Model) resolveSymbol(u unresolvedSymbol) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		s, err := u.client.ResolveWorkspaceSymbol(ctx, u.sym)
		if errors.Is(err, hlsp.ErrUnsupported) {
			err = nil
		}
		return lspResolvedSymbol{s.Location, u.client.Encoding, err}
	}
}

func (m *Model) lspResolvedSymbol(msg lspResolvedSymbol) tea.Cmd {
	if msg.err != nil {
		m.fail("symbol: " + oneLine(msg.err.Error()))
		return nil
	}
	return m.jumpTo(msg.loc, msg.enc)
}
