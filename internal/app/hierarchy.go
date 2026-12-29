package app

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
)

// hierarchies are the commands that walk a call or type hierarchy.
var hierarchies = map[string]struct {
	method, what string
}{
	"incoming-calls": {hlsp.PrepareCallHierarchy, "incoming calls"},
	"outgoing-calls": {hlsp.PrepareCallHierarchy, "outgoing calls"},
	"supertypes":     {hlsp.PrepareTypeHierarchy, "supertypes"},
	"subtypes":       {hlsp.PrepareTypeHierarchy, "subtypes"},
}

type hierarchyEntry struct {
	label string
	loc   hlsp.Location
}

type lspHierarchy struct {
	client  *hlsp.Client
	what    string
	of      string // the item asked about
	entries []hierarchyEntry
	err     error
}

// hierarchy asks about the function or type at the cursor and lists the
// answer: callers at their calls, callees and types at their names.
func (m *Model) hierarchy(name string) tea.Cmd {
	h := hierarchies[name]
	d := m.serverFor(h.method)
	if d == nil {
		m.fail("no language server offers " + h.what + " for " + m.b.name())
		return nil
	}
	m.syncDocuments()
	c, uri := d.srv.client, d.uri
	t := m.b.ed.Text()
	pos := hlsp.Position(t, m.b.ed.Selection().PrimaryRange().Cursor(t), c.Encoding)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		msg := lspHierarchy{client: c, what: h.what}
		var items []hlsp.HierarchyItem
		if h.method == hlsp.PrepareCallHierarchy {
			items, msg.err = c.PrepareCalls(ctx, uri, pos)
		} else {
			items, msg.err = c.PrepareTypes(ctx, uri, pos)
		}
		if msg.err != nil || len(items) == 0 {
			return msg
		}
		item := items[0]
		msg.of = item.Name
		entry := func(it hlsp.HierarchyItem, uri string, at lsp.Range) hierarchyEntry {
			label := it.Name
			if it.Detail != "" {
				label += "  " + it.Detail
			}
			return hierarchyEntry{label, hlsp.Location{URI: uri, Range: at}}
		}
		switch name {
		case "incoming-calls", "outgoing-calls":
			var calls []hlsp.Call
			if name == "incoming-calls" {
				calls, msg.err = c.IncomingCalls(ctx, item)
			} else {
				calls, msg.err = c.OutgoingCalls(ctx, item)
			}
			for _, call := range calls {
				at := call.Item.SelectionRange
				if name == "incoming-calls" && len(call.Ranges) > 0 {
					at = call.Ranges[0] // where the caller calls
				}
				msg.entries = append(msg.entries, entry(call.Item, call.Item.URI, at))
			}
		default:
			var types []hlsp.HierarchyItem
			if name == "supertypes" {
				types, msg.err = c.Supertypes(ctx, item)
			} else {
				types, msg.err = c.Subtypes(ctx, item)
			}
			for _, it := range types {
				msg.entries = append(msg.entries, entry(it, it.URI, it.SelectionRange))
			}
		}
		return msg
	}
}

func (m *Model) lspHierarchy(msg lspHierarchy) {
	switch {
	case msg.err != nil:
		m.fail(msg.what + ": " + oneLine(msg.err.Error()))
	case msg.of == "":
		m.message = "Nothing here to ask about " + msg.what + "."
	case len(msg.entries) == 0:
		m.message = fmt.Sprintf("No %s of %s.", msg.what, msg.of)
	default:
		m.picker, m.pickerKind = picker.New(fmt.Sprintf("%s of %s", msg.what, msg.of)), "locations"
		m.picker.Ordered = true
		items := make([]picker.Item, len(msg.entries))
		for i, e := range msg.entries {
			l := e.loc
			label := fmt.Sprintf("%s  %s:%d:%d", e.label, displayPath(hlsp.Path(l.URI)), l.Range.Start.Line+1, l.Range.Start.Character+1)
			items[i] = picker.Item{Label: label, Value: locationItem{l, msg.client.Encoding}}
		}
		m.picker.SetItems(items)
	}
}

type lspMonikers struct {
	monikers []lsp.Moniker
	err      error
}

// monikers asks for the monikers of the symbol at the cursor, which
// identify it across projects (as in an LSIF index), and shows them.
func (m *Model) monikers() tea.Cmd {
	d := m.serverFor(hlsp.Moniker)
	if d == nil {
		m.fail("no language server offers monikers for " + m.b.name())
		return nil
	}
	m.syncDocuments()
	c, uri := d.srv.client, d.uri
	t := m.b.ed.Text()
	pos := hlsp.Position(t, m.b.ed.Selection().PrimaryRange().Cursor(t), c.Encoding)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		ms, err := c.Monikers(ctx, uri, pos)
		return lspMonikers{ms, err}
	}
}

func (m *Model) lspMonikers(msg lspMonikers) {
	switch {
	case msg.err != nil:
		m.fail("monikers: " + oneLine(msg.err.Error()))
	case len(msg.monikers) == 0:
		m.message = "No monikers here."
	default:
		var parts []string
		for _, mk := range msg.monikers {
			s := mk.Scheme + ":" + mk.Identifier
			var about []string
			if mk.Kind != nil {
				about = append(about, string(*mk.Kind))
			}
			if mk.Unique != "" {
				about = append(about, "unique in "+string(mk.Unique))
			}
			if len(about) > 0 {
				s += " (" + strings.Join(about, ", ") + ")"
			}
			parts = append(parts, s)
		}
		m.message = strings.Join(parts, "; ")
	}
}
