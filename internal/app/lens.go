package app

import (
	"context"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
	"github.com/hang-editor/hang/internal/ui/picker"
)

// lens is a code lens at a byte offset, with its command resolved.
type lens struct {
	at     int
	client *hlsp.Client
	cmd    hlsp.Command
}

// lenses are a buffer's code lenses for one version of its text.
type lenses struct {
	version int
	list    []lens // by offset
}

type lspLenses struct {
	b       *buffer
	version int
	base    text.Rope
	c       *hlsp.Client
	lenses  []hlsp.Lens
	err     error
}

// maxResolved caps the lenses resolved for one answer.
const maxResolved = 200

// mapLenses moves lenses along with the edits since they were asked for.
func (b *buffer) mapLenses(l lenses) lenses {
	v := b.ed.Version()
	if l.version == v {
		return l
	}
	cs, ok := b.ed.ChangesSince(l.version)
	if !ok {
		return lenses{version: v}
	}
	out := make([]lens, 0, len(l.list))
	for _, x := range l.list {
		before, after := cs.MapPos(x.at, text.Before), cs.MapPos(x.at, text.After)
		if before == after {
			x.at = before
			out = append(out, x)
		}
	}
	return lenses{version: v, list: out}
}

// on returns the lenses that start on the line from from to to.
func (l lenses) on(from, to int) []lens {
	i := sort.Search(len(l.list), func(i int) bool { return l.list[i].at >= from })
	j := i
	for j < len(l.list) && l.list[j].at < to {
		j++
	}
	return l.list[i:j]
}

// lensLabel is what is drawn after a line with lenses.
func lensLabel(ls []lens) string {
	titles := make([]string, len(ls))
	for i, l := range ls {
		titles[i] = l.cmd.Title
	}
	return " " + strings.Join(titles, " | ") // after the space drawn for the line break
}

// syncLenses asks the shown buffer's server for code lenses after edits,
// one request at a time.
func (m *Model) syncLenses() tea.Cmd {
	b := m.b
	if b == nil {
		return nil
	}
	b.lenses = b.mapLenses(b.lenses)
	v := b.ed.Version()
	if b.lensBusy || b.lensAsked == v {
		return nil
	}
	var d *document
	for _, doc := range b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.CodeLens) {
			d = doc
			break
		}
	}
	if d == nil {
		return nil
	}
	m.syncDocuments()
	b.lensBusy, b.lensAsked = true, v
	c, uri, t := d.srv.client, d.uri, b.ed.Text()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		list, err := c.CodeLenses(ctx, uri)
		for i := range list {
			if i >= maxResolved {
				break
			}
			if l, err := c.ResolveLens(ctx, list[i]); err == nil {
				list[i] = l
			}
		}
		return lspLenses{b, v, t, c, list, err}
	}
}

func (m *Model) lspLenses(msg lspLenses) {
	b := msg.b
	b.lensBusy = false
	if msg.err != nil {
		return // keep the old lenses; the next edit asks again
	}
	list := make([]lens, 0, len(msg.lenses))
	for _, l := range msg.lenses {
		if l.Command != nil && l.Command.Title != "" {
			list = append(list, lens{hlsp.Offset(msg.base, l.Range.Start, msg.c.Encoding), msg.c, *l.Command})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].at < list[j].at })
	b.lenses = b.mapLenses(lenses{version: msg.version, list: list})
}

// lensItem is a code lens in the picker.
type lensItem struct{ l lens }

// lensesOnLine are the code lenses on the cursor's line that run
// something.
func (m *Model) lensesOnLine() []lens {
	b := m.b
	b.lenses = b.mapLenses(b.lenses)
	t := b.ed.Text()
	line := t.ByteToLine(b.ed.Selection().PrimaryRange().Cursor(t))
	end := t.Len() + 1
	if line < t.LenLines()-1 {
		end = t.LineStart(line + 1)
	}
	var out []lens
	for _, l := range b.lenses.on(t.LineStart(line), end) {
		if l.cmd.Command != "" {
			out = append(out, l)
		}
	}
	return out
}

// runLens runs the code lens on the cursor's line, or offers a choice
// when there are several.
func (m *Model) runLens() tea.Cmd {
	on := m.lensesOnLine()
	switch len(on) {
	case 0:
		m.message = "No code lenses on this line."
		return nil
	case 1:
		return m.executeLens(on[0])
	}
	m.picker, m.pickerKind = picker.New("Code lenses"), "code_lenses"
	m.picker.Ordered = true
	items := make([]picker.Item, len(on))
	for i, l := range on {
		items[i] = picker.Item{Label: l.cmd.Title, Value: lensItem{l}}
	}
	m.picker.SetItems(items)
	return nil
}

func (m *Model) executeLens(l lens) tea.Cmd {
	if l.cmd.Command == "" {
		return nil // a lens that only shows something, like a count
	}
	return m.executeCommand(l.client, l.cmd)
}
