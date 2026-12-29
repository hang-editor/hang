package app

import (
	"code.knabel.dev/zirric-lang/hang/internal/keys"
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
)

// completionTriggerLen is how long a word must be before the menu opens
// by itself, as Helix's completion-trigger-len.
const completionTriggerLen = 2

// completion is the open completion menu.
type completion struct {
	b      *buffer
	client *hlsp.Client
	// version and base are the editor version and text the server
	// answered for; its ranges are in base.
	version int
	base    text.Rope
	// start is where the completed word starts in the current text.
	start      int
	items      []hlsp.CompletionItem
	shown      []int // indexes of matching items, best first
	selected   int   // index into shown, -1 for none
	incomplete bool
	// resolved marks the items the server filled in, by index.
	resolved map[int]bool
}

// lspItem is a resolved completion item. accepted is set when the item
// was inserted before it was resolved: then only its additional edits
// are applied, mapped from base.
type lspItem struct {
	comp     *completion
	index    int
	item     hlsp.CompletionItem
	accepted bool
	err      error
}

type lspCompleted struct {
	seq     int
	b       *buffer
	client  *hlsp.Client
	version int
	base    text.Rope
	start   int
	manual  bool
	res     hlsp.Completions
	err     error
}

// wordStart returns where the word that ends at pos starts.
func wordStart(t text.Rope, pos int) int {
	line := t.LineStart(t.ByteToLine(pos))
	s := t.Slice(line, pos)
	i := len(s)
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if !isWordRune(r) {
			break
		}
		i -= n
	}
	return line + i
}

func isWordRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127 && r != utf8.RuneError
}

// complete asks for completions at the primary cursor. trigger is the
// character that triggered it; manual is set for ctrl+x.
func (m *Model) complete(trigger string, manual bool) tea.Cmd {
	var d *document
	for _, doc := range m.b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.Completion) {
			d = doc
			break
		}
	}
	if d == nil {
		if manual {
			m.fail("no language server offers completion for " + m.b.name())
		}
		return nil
	}
	m.syncDocuments()
	m.compSeq++
	seq, b, c, uri := m.compSeq, m.b, d.srv.client, d.uri
	t, version := b.ed.Text(), b.ed.Version()
	cur := b.ed.Selection().PrimaryRange().Cursor(t)
	pos := hlsp.Position(t, cur, c.Encoding)
	start := wordStart(t, cur)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		res, err := c.Complete(ctx, uri, pos, trigger)
		return lspCompleted{seq, b, c, version, t, start, manual, res, err}
	}
}

func (m *Model) lspCompleted(msg lspCompleted) {
	if msg.seq != m.compSeq || msg.b != m.b || !m.b.ed.Mode().Insert {
		return // a newer request is out, or the user moved on
	}
	if msg.err != nil {
		if msg.manual {
			m.fail("completion: " + oneLine(msg.err.Error()))
		}
		return
	}
	cs, ok := m.b.ed.ChangesSince(msg.version)
	if !ok {
		return
	}
	comp := &completion{b: msg.b, client: msg.client, version: msg.version, base: msg.base,
		start: cs.MapPos(msg.start, text.Before), items: msg.res.Items, incomplete: msg.res.Incomplete,
		resolved: map[int]bool{}}
	m.comp = comp
	m.refilter()
	if m.comp == nil && msg.manual {
		m.message = "No completion available."
	}
}

// refilter ranks the items by what was typed since the word start, and
// closes the menu when the cursor left the word or nothing matches.
func (m *Model) refilter() {
	c := m.comp
	t := c.b.ed.Text()
	cur := c.b.ed.Selection().PrimaryRange().Cursor(t)
	if c.b != m.b || !m.b.ed.Mode().Insert || cur < c.start || t.ByteToLine(cur) != t.ByteToLine(c.start) {
		m.comp = nil
		return
	}
	typed := t.Slice(c.start, cur)
	type ranked struct{ i, score int }
	var rs []ranked
	for i, it := range c.items {
		f := it.FilterText
		if f == "" {
			f = it.Label
		}
		if score, ok := picker.Score(typed, f); ok {
			rs = append(rs, ranked{i, score})
		}
	}
	sort.SliceStable(rs, func(a, b int) bool {
		if rs[a].score != rs[b].score {
			return rs[a].score > rs[b].score
		}
		return c.items[rs[a].i].SortText < c.items[rs[b].i].SortText
	})
	c.shown, c.selected = c.shown[:0], -1
	for _, r := range rs {
		c.shown = append(c.shown, r.i)
	}
	if len(c.shown) == 0 {
		m.comp = nil
	}
}

// completionKey handles a key while the menu is open; false passes it on
// to the editor.
func (m *Model) completionKey(k string) bool {
	c := m.comp
	n := len(c.shown)
	switch k {
	case "tab", "ctrl+n", "down":
		c.selected = (c.selected + 1) % n
	case "shift+tab", "ctrl+p", "up":
		if c.selected <= 0 {
			c.selected = n - 1
		} else {
			c.selected--
		}
	case "enter":
		if c.selected < 0 {
			m.comp = nil
			return false
		}
		m.acceptSelected()
	case "esc", "ctrl+c":
		m.comp = nil
	default:
		// A commit character of the picked item accepts it, and is then
		// typed as usual.
		if ch := keys.KeyText(k); ch != "" && c.selected >= 0 && slices.Contains(c.items[c.shown[c.selected]].Commit, ch) {
			m.acceptSelected()
		}
		return false
	}
	return true
}

// acceptSelected inserts the selected item and closes the menu, resolving
// the item's additional edits afterwards when the server sends them
// lazily.
func (m *Model) acceptSelected() {
	c := m.comp
	i := c.shown[c.selected]
	m.accept(c.items[i])
	m.comp = nil
	if !c.resolved[i] && len(c.items[i].Additional) == 0 && c.client.CanResolve(c.items[i]) {
		m.compCmd = m.resolveItem(c, i, true)
	}
}

// afterInsertKey keeps the menu in step with typing, and opens it on a
// trigger character or a word long enough.
func (m *Model) afterInsertKey(k string, before int) tea.Cmd {
	if m.comp != nil {
		m.refilter()
	}
	ed := m.b.ed
	if !ed.Mode().Insert || ed.Version() == before {
		return nil
	}
	typed := k
	if k == "space" {
		typed = " "
	}
	if utf8.RuneCountInString(typed) != 1 {
		return nil
	}
	for _, d := range m.b.docs {
		if d.srv.client == nil {
			continue
		}
		for _, tc := range d.srv.client.TriggerCharacters() {
			if tc == typed {
				return m.complete(typed, false)
			}
		}
	}
	r, _ := utf8.DecodeRuneInString(typed)
	if !isWordRune(r) {
		return nil
	}
	t := ed.Text()
	cur := ed.Selection().PrimaryRange().Cursor(t)
	if m.comp == nil && utf8.RuneCountInString(t.Slice(wordStart(t, cur), cur)) >= completionTriggerLen ||
		m.comp != nil && m.comp.incomplete {
		return m.complete("", false)
	}
	return nil
}

// accept inserts an item: its text edit or its text in place of the typed
// word, at every cursor that typed the same, then its additional edits.
func (m *Model) accept(it hlsp.CompletionItem) {
	c := m.comp
	ed := c.b.ed
	t := ed.Text()
	cs, ok := ed.ChangesSince(c.version)
	if !ok {
		return
	}
	enc := c.client.Encoding
	at := func(p lsp.Position, assoc text.Assoc) int {
		return cs.MapPos(hlsp.Offset(c.base, p, enc), assoc)
	}
	cur := ed.Selection().PrimaryRange().Cursor(t)
	from, to := c.start, cur
	if it.Edit != nil {
		from, to = at(it.Edit.Start, text.Before), max(at(it.Edit.End, text.After), cur)
		from = min(from, cur)
	}
	// The cursor goes to the end of the insertion; a snippet selects its
	// first tabstop instead.
	insert, selTo := it.Insert, len(it.Insert)
	var stops [][]hlsp.Span
	if it.Snippet {
		insert, stops = hlsp.SnippetStops(it.Insert)
		selTo = len(insert)
	}
	typed := t.Slice(from, cur)
	edits := []text.Edit{{From: from, To: to, Text: insert}}
	for i, r := range ed.Selection().Ranges {
		if i == ed.Selection().Primary {
			continue
		}
		p := r.Cursor(t)
		if p-len(typed) >= 0 && t.Slice(p-len(typed), p) == typed {
			edits = append(edits, text.Edit{From: p - len(typed), To: p + (to - cur), Text: insert})
		}
	}
	for _, a := range it.Additional {
		edits = append(edits, text.Edit{From: at(a.Range.Start, text.Before), To: at(a.Range.End, text.After), Text: a.NewText})
	}
	sort.SliceStable(edits, func(a, b int) bool { return edits[a].From < edits[b].From })
	kept := edits[:0]
	for _, e := range edits {
		if e.From > e.To || e.To > t.Len() || len(kept) > 0 && e.From < kept[len(kept)-1].To {
			continue
		}
		kept = append(kept, e)
	}
	// Where the primary edit's text lands, to put the cursor in it.
	shift := 0
	for _, e := range kept {
		if e.From == from && e.Text == insert && e.To == to {
			break
		}
		shift += len(e.Text) - (e.To - e.From)
	}
	if err := ed.ApplyEdits(kept); err != nil {
		m.fail("completion: " + err.Error())
		return
	}
	// Move the cursor, keeping the shape insert mode gave the range.
	nt := ed.Text()
	want := from + shift + selTo
	sel := ed.Selection()
	r := sel.Ranges[sel.Primary]
	delta := want - r.Cursor(nt)
	sel.Ranges = append([]text.Range(nil), sel.Ranges...)
	sel.Ranges[sel.Primary] = text.Range{Anchor: clamp(r.Anchor+delta, 0, nt.Len()), Head: clamp(r.Head+delta, 0, nt.Len())}
	ed.SetSelection(sel.EnsureInvariants(nt))
	if stops != nil {
		m.startSnippet(c.b, from+shift, stops)
	}
}

// resolveSelected asks the server for the rest of the selected item, once.
func (m *Model) resolveSelected() tea.Cmd {
	c := m.comp
	if c == nil || c.selected < 0 {
		return nil
	}
	i := c.shown[c.selected]
	if c.resolved[i] || !c.client.CanResolve(c.items[i]) {
		return nil
	}
	c.resolved[i] = true // asked; a failure is not asked again
	return m.resolveItem(c, i, false)
}

func (m *Model) resolveItem(c *completion, i int, accepted bool) tea.Cmd {
	client, it := c.client, c.items[i]
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		res, err := client.ResolveCompletion(ctx, it)
		return lspItem{c, i, res, accepted, err}
	}
}

func (m *Model) lspItem(msg lspItem) {
	c := msg.comp
	if msg.err != nil {
		return
	}
	if !msg.accepted {
		if m.comp == c {
			c.items[msg.index] = msg.item
		}
		return
	}
	// Inserted already: apply what the insertion did not have.
	ed := c.b.ed
	cs, ok := ed.ChangesSince(c.version)
	if !ok || len(msg.item.Additional) == 0 {
		return
	}
	t := ed.Text()
	var edits []text.Edit
	for _, a := range msg.item.Additional {
		from := cs.MapPos(hlsp.Offset(c.base, a.Range.Start, c.client.Encoding), text.Before)
		to := cs.MapPos(hlsp.Offset(c.base, a.Range.End, c.client.Encoding), text.After)
		if from > to || to > t.Len() || len(edits) > 0 && from < edits[len(edits)-1].To {
			return // the text changed under the edits
		}
		edits = append(edits, text.Edit{From: from, To: to, Text: a.NewText})
	}
	if err := ed.ApplyEdits(edits); err != nil {
		m.fail("completion: " + err.Error())
	}
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

var (
	styleMenu           = lipgloss.NewStyle().Background(lipgloss.Color("#1f2335")).Foreground(lipgloss.Color("#c0caf5"))
	styleMenuSelected   = lipgloss.NewStyle().Background(lipgloss.Color("#364a82")).Foreground(lipgloss.Color("#c0caf5"))
	styleMenuKind       = lipgloss.NewStyle().Foreground(lipgloss.Color("#7aa2f7"))
	styleMenuDeprecated = lipgloss.NewStyle().Strikethrough(true)
)

const menuRows = 10

var kindNames = map[lsp.CompletionItemKind]string{
	1: "text", 2: "method", 3: "function", 4: "constructor", 5: "field", 6: "variable", 7: "class",
	8: "interface", 9: "module", 10: "property", 11: "unit", 12: "value", 13: "enum", 14: "keyword",
	15: "snippet", 16: "color", 17: "file", 18: "reference", 19: "folder", 20: "enum_member",
	21: "constant", 22: "struct", 23: "event", 24: "operator", 25: "type_param",
}

// renderCompletionDoc draws the selected item's detail and documentation,
// or "" when it has none.
func (m *Model) renderCompletionDoc(width, height int) string {
	c := m.comp
	if c.selected < 0 {
		return ""
	}
	it := c.items[c.shown[c.selected]]
	body := it.Doc
	if it.Detail != "" {
		body = "```\n" + it.Detail + "\n```\n" + body
	}
	if strings.TrimSpace(body) == "" {
		return ""
	}
	return renderHover(body, width, height)
}

// renderCompletion draws the menu: a page of items around the selected
// one, label and kind.
func (m *Model) renderCompletion(maxWidth int) string {
	c := m.comp
	first := 0
	if c.selected >= menuRows {
		first = c.selected - menuRows + 1
	}
	last := min(first+menuRows, len(c.shown))
	labelW, kindW := 0, 0
	for _, i := range c.shown[first:last] {
		labelW = max(labelW, lipgloss.Width(c.items[i].Label))
		kindW = max(kindW, len(kindNames[c.items[i].Kind]))
	}
	labelW = min(labelW, max(maxWidth-kindW-3, 8))
	var rows []string
	for n, i := range c.shown[first:last] {
		it := c.items[i]
		label := truncate(it.Label, labelW)
		if it.Deprecated {
			label = styleMenuDeprecated.Render(label)
		}
		style := styleMenu
		if first+n == c.selected {
			style = styleMenuSelected
		}
		kind := styleMenuKind.Inherit(style).Render(fmt.Sprintf("%*s", kindW, kindNames[it.Kind]))
		rows = append(rows, style.Render(" "+label+strings.Repeat(" ", labelW-lipgloss.Width(label))+" ")+kind+style.Render(" "))
	}
	return strings.Join(rows, "\n")
}

func truncate(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
