package app

import (
	"context"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"typefox.dev/lsp"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
	"github.com/hang-editor/hang/internal/ui/picker"
)

const requestTimeout = 10 * time.Second

var requests = map[string]struct {
	method, what, title string
}{
	"definition":        {hlsp.Definition, "definition", "Definitions"},
	"declaration":       {hlsp.Declaration, "declaration", "Declarations"},
	"type_definition":   {hlsp.TypeDefinition, "type definition", "Type definitions"},
	"implementation":    {hlsp.Implementation, "implementation", "Implementations"},
	"references":        {hlsp.References, "reference", "References"},
	"hover":             {hlsp.Hover, "hover", ""},
	"select_references": {hlsp.DocumentHighlight, "highlights", ""},
}

type (
	lspLocations struct {
		name   string
		client *hlsp.Client
		locs   []hlsp.Location
		err    error
	}
	lspHover struct {
		b       *buffer
		version int
		text    string
		err     error
	}
)

// lspRequest sends a request about the primary cursor to the first server
// of the shown buffer that offers it.
func (m *Model) lspRequest(name string) tea.Cmd {
	req, ok := requests[name]
	if !ok {
		return nil
	}
	m.syncDocuments()
	var d *document
	for _, doc := range m.b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(req.method) {
			d = doc
			break
		}
	}
	if d == nil {
		m.fail("no language server offers " + req.what + " for " + m.b.name())
		return nil
	}
	c, uri, b, version := d.srv.client, d.uri, m.b, m.b.ed.Version()
	t := b.ed.Text()
	pos := hlsp.Position(t, b.ed.Selection().PrimaryRange().Cursor(t), c.Encoding)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		switch name {
		case "hover":
			s, err := c.HoverText(ctx, uri, pos)
			return lspHover{b, version, s, err}
		case "select_references":
			rs, err := c.Highlights(ctx, uri, pos)
			return lspHighlights{b, version, t, c.Encoding, rs, err}
		}
		locs, err := c.Locations(ctx, req.method, uri, pos)
		return lspLocations{name, c, locs, err}
	}
}

func (m *Model) lspLocations(msg lspLocations) tea.Cmd {
	req := requests[msg.name]
	switch {
	case msg.err != nil:
		m.fail(fmt.Sprintf("%s: %s", req.what, oneLine(msg.err.Error())))
	case len(msg.locs) == 0:
		m.message = fmt.Sprintf("No %s found.", req.what)
	case len(msg.locs) == 1:
		return m.jumpTo(msg.locs[0], msg.client.Encoding)
	default:
		m.picker, m.pickerKind = picker.New(req.title), "locations"
		m.picker.Ordered = true
		lines := map[string][]string{}
		items := make([]picker.Item, 0, len(msg.locs))
		rows := make([][]string, 0, len(msg.locs))
		for _, l := range msg.locs {
			place, text := m.locationLabel(l, lines)
			rows = append(rows, []string{place, text})
			items = append(items, picker.Item{Value: locationItem{l, msg.client.Encoding}})
		}
		for i, label := range picker.Columns(rows) {
			items[i].Label = label
		}
		m.picker.SetItems(items)
	}
	return nil
}

// locationItem is a picker entry to jump to.
type locationItem struct {
	loc hlsp.Location
	enc lsp.PositionEncodingKind
}

// locationLabel shows a location as "path:line:col" and the text of its
// line.
func (m *Model) locationLabel(l hlsp.Location, cache map[string][]string) (string, string) {
	path := hlsp.Path(l.URI)
	line := int(l.Range.Start.Line)
	label := fmt.Sprintf("%s:%d:%d", displayPath(path), line+1, l.Range.Start.Character+1)
	lines, ok := cache[path]
	if !ok {
		if b := m.bufferOf(path); b != nil {
			lines = strings.Split(b.ed.Text().String(), "\n")
		} else if text, _, err := m.fileText(path); err == nil {
			lines = strings.Split(text, "\n")
		}
		cache[path] = lines
	}
	if line < len(lines) {
		return label, strings.TrimSpace(lines[line])
	}
	return label, ""
}

// displayPath shows a path relative to the working directory when inside
// it.
func displayPath(path string) string { return displayPaths()(path) }

// displayPaths is displayPath for a list of paths: it asks for the
// working folder once, which costs two file system calls, not once for
// each of thousands of diagnostics or symbols.
func displayPaths() func(path string) string {
	wd, err := os.Getwd()
	var last, shown string // lists tend to name one file many times
	return func(path string) string {
		if path == last && path != "" {
			return shown
		}
		last, shown = path, path
		if err == nil {
			if rel, err := filepath.Rel(wd, path); err == nil && !strings.HasPrefix(rel, "..") {
				shown = rel
			}
		}
		return shown
	}
}

func (m *Model) bufferOf(path string) *buffer {
	for _, b := range m.bufs {
		if b.path != "" && samePath(b.path, path) {
			return b
		}
	}
	return nil
}

// jumpTo opens a location's file in the focused window and puts the cursor
// at the start of its range, as Helix does.
func (m *Model) jumpTo(l hlsp.Location, enc lsp.PositionEncodingKind) tea.Cmd {
	path := hlsp.Path(l.URI)
	var b *buffer
	switch {
	case path != "":
		if b = m.bufferOf(path); b == nil {
			var err error
			if b, err = m.openFile(path); err != nil {
				m.fail(err.Error())
				return nil
			}
		}
	default:
		if b = m.bufferOfURI(l.URI); b == nil {
			return m.fetchContent(l, enc)
		}
	}
	m.showAt(b, l, enc)
	return nil
}

// showAt shows b with the range of l selected, as a jump.
func (m *Model) showAt(b *buffer, l hlsp.Location, enc lsp.PositionEncodingKind) {
	if b == m.b {
		m.b.ed.PushJump()
	}
	m.show(b)
	t := b.ed.Text()
	from, to := hlsp.Offset(t, l.Range.Start, enc), hlsp.Offset(t, l.Range.End, enc)
	b.ed.SetSelection(text.Single(to, from).EnsureInvariants(t))
	m.scroll()
}

func (m *Model) lspHover(msg lspHover) {
	switch {
	case msg.err != nil:
		m.fail("hover: " + oneLine(msg.err.Error()))
	case msg.b != m.b || msg.version != m.b.ed.Version():
		// the text changed meanwhile: the answer is about something else
	case strings.TrimSpace(msg.text) == "":
		m.message = "No hover information available."
	default:
		m.hover = msg.text
	}
}

var (
	styleHover     lipgloss.Style
	styleHoverCode lipgloss.Style
)

// renderHover draws hover text as a box at most width wide and height
// tall: code blocks lose their fences and get a color; other markdown is
// shown as written. The caller makes control characters visible in text
// from outside, before styling it.
func renderHover(s string, width, height int) string {
	lines := renderMarkdown(s, max(width-4, 10))
	inner := max(width-4, 10)
	body := lipgloss.NewStyle().Width(inner).Render(strings.Join(lines, "\n"))
	rows := strings.Split(body, "\n")
	// Wrapping at a hyphen keeps the spaces before it, past the width.
	for i, r := range rows {
		if lipgloss.Width(r) > inner {
			rows[i] = ansi.Truncate(r, inner, "")
		}
	}
	// Trailing blank rows waste space.
	for len(rows) > 1 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	if max(height-2, 1) < len(rows) {
		rows = append(rows[:max(height-3, 0)], "…")
	}
	// Shrink to the widest row.
	w := 0
	for _, r := range rows {
		w = max(w, lipgloss.Width(r))
	}
	return styleHover.Render(lipgloss.NewStyle().Width(w).Render(strings.Join(rows, "\n")))
}

type lspHighlights struct {
	b       *buffer
	version int
	base    text.Rope
	enc     lsp.PositionEncodingKind
	ranges  []lsp.Range
	err     error
}

// lspHighlights selects every use of the symbol, as Helix's
// select-references-to-symbol-under-cursor: the use under the cursor is
// the primary selection.
func (m *Model) lspHighlights(msg lspHighlights) {
	switch {
	case msg.err != nil:
		m.fail("highlights: " + oneLine(msg.err.Error()))
		return
	case msg.b != m.b || msg.version != m.b.ed.Version():
		return // the text or the buffer changed meanwhile
	case len(msg.ranges) == 0:
		m.message = "No references found."
		return
	}
	ed := msg.b.ed
	t := ed.Text()
	cur := ed.Selection().PrimaryRange().Cursor(t)
	sel := text.Selection{}
	for _, r := range msg.ranges {
		from := hlsp.Offset(msg.base, r.Start, msg.enc)
		to := hlsp.Offset(msg.base, r.End, msg.enc)
		if from <= cur && cur < to {
			sel.Primary = len(sel.Ranges)
		}
		sel.Ranges = append(sel.Ranges, text.Range{Anchor: from, Head: to})
	}
	ed.SetSelection(sel.EnsureInvariants(t))
}
