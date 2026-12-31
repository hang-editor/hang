package app

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/ui/picker"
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
	item  hlsp.HierarchyItem
}

// hierarchyNode is an entry of a hierarchy tree: where it is, and the
// server's item to ask about its own callers, callees or types.
type hierarchyNode struct {
	loc  locationItem
	item hlsp.HierarchyItem
}

type lspHierarchy struct {
	client  *hlsp.Client
	name    string // the command
	what    string
	of      string // the item asked about
	entries []hierarchyEntry
	err     error
	// parent is set for the children of an opened entry.
	parent *hierarchyNode
}

// hierarchy asks about the function or type at the cursor and lists the
// answer as a tree: each entry opens to the same question about it.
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
		msg := lspHierarchy{client: c, name: name, what: h.what}
		var items []hlsp.HierarchyItem
		if h.method == hlsp.PrepareCallHierarchy {
			items, msg.err = c.PrepareCalls(ctx, uri, pos)
		} else {
			items, msg.err = c.PrepareTypes(ctx, uri, pos)
		}
		if msg.err != nil || len(items) == 0 {
			return msg
		}
		msg.of = items[0].Name
		msg.entries, msg.err = hierarchyStep(ctx, c, name, items[0])
		return msg
	}
}

// expandHierarchy asks the same question about an opened entry.
func (m *Model) expandHierarchy(h *hierarchyNode) tea.Cmd {
	c, name := m.hierClient, m.hierName
	if c == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		msg := lspHierarchy{client: c, name: name, what: hierarchies[name].what, of: h.item.Name, parent: h}
		msg.entries, msg.err = hierarchyStep(ctx, c, name, h.item)
		return msg
	}
}

// hierarchyStep answers one level: callers at their calls, callees and
// types at their names.
func hierarchyStep(ctx context.Context, c *hlsp.Client, name string, item hlsp.HierarchyItem) ([]hierarchyEntry, error) {
	entry := func(it hlsp.HierarchyItem, at lsp.Range) hierarchyEntry {
		label := it.Name
		if it.Detail != "" {
			label += "  " + it.Detail
		}
		return hierarchyEntry{label, hlsp.Location{URI: it.URI, Range: at}, it}
	}
	var out []hierarchyEntry
	switch name {
	case "incoming-calls", "outgoing-calls":
		var calls []hlsp.Call
		var err error
		if name == "incoming-calls" {
			calls, err = c.IncomingCalls(ctx, item)
		} else {
			calls, err = c.OutgoingCalls(ctx, item)
		}
		if err != nil {
			return nil, err
		}
		for _, call := range calls {
			at := call.Item.SelectionRange
			if name == "incoming-calls" && len(call.Ranges) > 0 {
				at = call.Ranges[0] // where the caller calls
			}
			out = append(out, entry(call.Item, at))
		}
	default:
		var types []hlsp.HierarchyItem
		var err error
		if name == "supertypes" {
			types, err = c.Supertypes(ctx, item)
		} else {
			types, err = c.Subtypes(ctx, item)
		}
		if err != nil {
			return nil, err
		}
		for _, it := range types {
			out = append(out, entry(it, it.SelectionRange))
		}
	}
	return out, nil
}

func (m *Model) hierarchyItems(msg lspHierarchy) []picker.Item {
	items := make([]picker.Item, len(msg.entries))
	displayPath := displayPaths()
	for i, e := range msg.entries {
		l := e.loc
		label := fmt.Sprintf("%s  %s:%d:%d", e.label, displayPath(hlsp.Path(l.URI)), l.Range.Start.Line+1, l.Range.Start.Character+1)
		items[i] = picker.Item{Label: label, Value: &hierarchyNode{locationItem{l, msg.client.Encoding}, e.item}, Lazy: true}
	}
	return items
}

func (m *Model) lspHierarchy(msg lspHierarchy) {
	if msg.parent != nil { // the children of an opened entry
		if m.picker == nil || m.pickerKind != "locations" {
			return
		}
		if msg.err != nil {
			m.fail(msg.what + ": " + oneLine(msg.err.Error()))
		}
		m.picker.AddChildren(msg.parent, m.hierarchyItems(msg))
		return
	}
	switch {
	case msg.err != nil:
		m.fail(msg.what + ": " + oneLine(msg.err.Error()))
	case msg.of == "":
		m.message = "Nothing here to ask about " + msg.what + "."
	case len(msg.entries) == 0:
		m.message = fmt.Sprintf("No %s of %s.", msg.what, msg.of)
	default:
		m.picker, m.pickerKind = picker.New(fmt.Sprintf("%s of %s", msg.what, msg.of)), "locations"
		m.picker.Ordered, m.picker.Tree = true, true
		m.hierClient, m.hierName = msg.client, msg.name
		m.picker.SetItems(m.hierarchyItems(msg))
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
