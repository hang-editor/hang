// Package picker is a fuzzy list to choose from: files, buffers, and later
// symbols, diagnostics and anything plugins offer. It ranks items with
// fzf's matching algorithm.
package picker

import (
	"cmp"
	"fmt"
	"github.com/hang-editor/hang/internal/text"
	"image/color"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/junegunn/fzf/src/algo"
	"github.com/junegunn/fzf/src/util"
	"github.com/rivo/uniseg"
)

var initAlgo sync.Once

// Item is one entry. Label is what is shown and matched.
type Item struct {
	Label string
	Value any
	// Depth places the item in a Tree picker: items come in tree order,
	// each followed by its children one level deeper.
	Depth int
	// Lazy marks an item of a Tree picker whose children are not known
	// yet: opening it returns Expand, and AddChildren brings them.
	Lazy bool
}

type match struct {
	item  int
	score int
}

// Picker is the state of an open picker.
type Picker struct {
	terms []term // the query's, as the matches were filtered by
	// narrowed are the items the query narrowedBy matched, in their
	// order: a query that only adds to it matches among them alone, as
	// a longer fuzzy query matches no more than a shorter one does.
	// nil when the items changed since.
	narrowed   []int
	narrowedBy string
	// pageRows is how many items the last View showed, for ctrl+u and ctrl+d.
	pageRows int
	Title    string
	// Loading is shown until items arrive.
	Loading bool
	// Ordered keeps the items' order among equal matches, instead of
	// preferring shorter labels.
	Ordered bool
	// Unfiltered shows every item in order, whatever the query: the query
	// is the program's to answer, as a global search's pattern.
	Unfiltered bool
	// Checkable shows a box before each item, all checked when the items
	// are set: tab checks or unchecks the selected one and moves on,
	// ctrl+a all that match. Checked lists them.
	Checkable bool
	// Unchecked starts a Checkable picker's items unchecked.
	Unchecked bool
	// FreeText takes what is typed as the answer: enter chooses even when
	// nothing matches, and the program reads Query.
	FreeText bool
	// Tree shows the items as a tree while nothing is typed: an item's
	// children show once it is opened with right, and left closes it or
	// goes to its parent. A query searches every item, as a list.
	Tree bool
	// OpenTop opens the top level of a Tree picker when the items are
	// set, showing the second.
	OpenTop bool

	open    []bool // by item, in a Tree picker
	checks  []bool
	items   []Item
	chars   []util.Chars
	query   []rune
	at      int // the text cursor in query, in runes
	matches []match
	cursor  int
}

// New returns an empty picker.
func New(title string) *Picker {
	initAlgo.Do(func() { algo.Init("default") })
	return &Picker{Title: title}
}

// SetItems replaces the items and filters them again.
func (p *Picker) SetItems(items []Item) {
	p.items = items
	p.open = make([]bool, len(items))
	if p.OpenTop {
		for i, it := range items {
			p.open[i] = it.Depth == 0 && !it.Lazy
		}
	}
	p.checks = make([]bool, len(items))
	for i := range p.checks {
		p.checks[i] = !p.Unchecked
	}
	p.chars = make([]util.Chars, len(items))
	for i, it := range items {
		p.chars[i] = util.ToChars([]byte(it.Label))
	}
	p.Loading = false
	p.narrowed = nil
	p.filter()
}

// Reselect selects the first shown item it says yes to, if any.
func (p *Picker) Reselect(is func(Item) bool) {
	for i, m := range p.matches {
		if is(p.items[m.item]) {
			p.cursor = i
			return
		}
	}
}

// Query returns what was typed.
func (p *Picker) Query() string { return string(p.query) }

// SetQuery replaces what was typed.
func (p *Picker) SetQuery(q string) {
	p.query = []rune(q)
	p.at = len(p.query)
	p.filter()
}

// insert types r at the text cursor.
func (p *Picker) insert(r rune) {
	p.query = append(p.query[:p.at], append([]rune{r}, p.query[p.at:]...)...)
	p.at++
	p.filter()
}

// cut deletes the query's runes from..to.
func (p *Picker) cut(from, to int) {
	if from >= to {
		return
	}
	p.query = append(p.query[:from], p.query[to:]...)
	p.at = from
	p.filter()
}

// Len returns how many items match.
func (p *Picker) Len() int { return len(p.matches) }

// Selected returns the item under the cursor.
func (p *Picker) Selected() (Item, bool) {
	if p.cursor >= len(p.matches) {
		return Item{}, false
	}
	return p.items[p.matches[p.cursor].item], true
}

// ItemAt returns an item by the position it was set at.
func (p *Picker) ItemAt(i int) (Item, bool) {
	if i < 0 || i >= len(p.items) {
		return Item{}, false
	}
	return p.items[i], true
}

// Checked returns the checked items, in the order they were set.
func (p *Picker) Checked() []Item {
	var out []Item
	for i, it := range p.items {
		if p.checks[i] {
			out = append(out, it)
		}
	}
	return out
}

// toggleAll unchecks the matching items if all are checked, else checks
// them all.
func (p *Picker) toggleAll() {
	all := true
	for _, m := range p.matches {
		all = all && p.checks[m.item]
	}
	for _, m := range p.matches {
		p.checks[m.item] = !all
	}
}

// Matches returns the labels of matching items in rank order, for tests.
func (p *Picker) Matches() []string {
	out := make([]string, len(p.matches))
	for i, m := range p.matches {
		out[i] = p.items[m.item].Label
	}
	return out
}

func (p *Picker) filter() {
	p.cursor = 0
	p.matches = p.matches[:0]
	if p.Unfiltered {
		for i := range p.items {
			p.matches = append(p.matches, match{item: i})
		}
		return
	}
	p.terms = terms(string(p.query))
	if p.Tree && len(p.terms) == 0 {
		p.matches = p.treeRows()
		return
	}
	query := string(p.query)
	if p.narrowed != nil && strings.TrimSpace(p.narrowedBy) != "" && strings.HasPrefix(query, p.narrowedBy) {
		p.matches = p.matchAll(len(p.narrowed), func(k int) int { return p.narrowed[k] }, p.matches)
	} else {
		p.matches = p.matchAll(len(p.items), func(k int) int { return k }, p.matches)
	}
	p.narrowed, p.narrowedBy = p.narrowed[:0], query
	for _, m := range p.matches { // still in the items' order
		p.narrowed = append(p.narrowed, m.item)
	}
	if p.narrowed == nil {
		p.narrowed = []int{}
	}
	slices.SortStableFunc(p.matches, func(ma, mb match) int {
		if ma.score != mb.score {
			return cmp.Compare(mb.score, ma.score)
		}
		if p.Ordered {
			return cmp.Compare(ma.item, mb.item)
		}
		return cmp.Compare(len(p.items[ma.item].Label), len(p.items[mb.item].Label))
	})
}

// treeRows are the items shown in a Tree picker without a query: those
// whose ancestors are all open, in tree order.
func (p *Picker) treeRows() []match {
	var out []match
	hidden := -1 // items deeper than this are inside a closed item
	for i, it := range p.items {
		if hidden >= 0 && it.Depth > hidden {
			continue
		}
		hidden = -1
		out = append(out, match{item: i})
		if !p.open[i] {
			hidden = it.Depth
		}
	}
	return out
}

// hasChildren reports whether item i has children in a Tree picker.
func (p *Picker) hasChildren(i int) bool {
	return p.items[i].Lazy || i+1 < len(p.items) && p.items[i+1].Depth > p.items[i].Depth
}

// AddChildren puts the children of the item whose Value is parent after
// it, one level deeper, and opens it; no children leaves it a leaf. The
// selection stays on the item it was on.
func (p *Picker) AddChildren(parent any, children []Item) bool {
	at := -1
	for i, it := range p.items {
		if it.Lazy && it.Value == parent {
			at = i
			break
		}
	}
	if at < 0 {
		return false
	}
	var selected any
	if it, ok := p.Selected(); ok {
		selected = it.Value
	}
	p.items[at].Lazy = false
	for i := range children {
		children[i].Depth = p.items[at].Depth + 1
	}
	insert := func(xs []Item) []Item { return append(xs[:at+1:at+1], append(children, p.items[at+1:]...)...) }
	p.items = insert(p.items)
	n := len(children)
	grow := func(bs []bool, v bool) []bool {
		out := append([]bool{}, bs[:at+1]...)
		for range n {
			out = append(out, v)
		}
		return append(out, bs[at+1:]...)
	}
	p.open, p.checks = grow(p.open, false), grow(p.checks, true)
	p.open[at] = n > 0
	p.chars = make([]util.Chars, len(p.items))
	for i, it := range p.items {
		p.chars[i] = util.ToChars([]byte(it.Label))
	}
	p.narrowed = nil
	p.filter()
	for k, m := range p.matches {
		if p.items[m.item].Value == selected {
			p.cursor = k
		}
	}
	return true
}

// treeKey opens or closes the selected item of a Tree picker, keeping it
// selected, or with left on a closed one goes to its parent. It reports
// whether a lazy item's children are wanted.
func (p *Picker) treeKey(open bool) bool {
	if p.cursor >= len(p.matches) {
		return false
	}
	i := p.matches[p.cursor].item
	switch {
	case open && p.items[i].Lazy:
		return true // the program brings the children
	case open && p.hasChildren(i):
		p.open[i] = true
	case !open && p.open[i]:
		p.open[i] = false
	case !open:
		for j := i - 1; j >= 0; j-- { // the parent
			if p.items[j].Depth < p.items[i].Depth {
				i = j
				break
			}
		}
	default:
		return false
	}
	p.matches = p.treeRows()
	for n, m := range p.matches {
		if m.item == i {
			p.cursor = n
		}
	}
	return false
}

// Reveal opens the ancestors of item i, by the position it was set at,
// in a Tree picker and selects it.
func (p *Picker) Reveal(i int) {
	if i < 0 || i >= len(p.items) {
		return
	}
	d := p.items[i].Depth
	for j := i - 1; j >= 0 && d > 0; j-- {
		if p.items[j].Depth < d {
			p.open[j], d = true, p.items[j].Depth
		}
	}
	if len(p.query) == 0 && p.Tree {
		p.matches = p.treeRows()
		for n, m := range p.matches {
			if m.item == i {
				p.cursor = n
			}
		}
	}
}

// pattern is what a query matches with: case-insensitive unless it has
// an upper-case letter, and without accents, as the matcher takes them
// off the items: "été" finds été.txt, written with é or with e and a
// combining accent.
func pattern(query string) (caseSensitive bool, pat []rune) {
	caseSensitive = strings.ToLower(query) != query
	if !caseSensitive {
		query = strings.ToLower(query)
	}
	for _, r := range algo.NormalizeRunes([]rune(query)) {
		if !unicode.Is(unicode.Mn, r) {
			pat = append(pat, r)
		}
	}
	return caseSensitive, pat
}

// parallelFrom is how many candidates make matching worth spreading over
// the processors.
const parallelFrom = 20_000

// matchAll appends the matches among n candidates, the item of the k-th
// being item(k), to out, in the candidates' order. Many candidates are
// matched in chunks on all processors, each with a slab of its own.
func (p *Picker) matchAll(n int, item func(k int) int, out []match) []match {
	workers := min(runtime.GOMAXPROCS(0), n/parallelFrom*2)
	if workers <= 1 {
		slab := util.MakeSlab(100*1024, 2048)
		for k := range n {
			if m, ok := p.matchItem(item(k), p.terms, slab); ok {
				out = append(out, m)
			}
		}
		return out
	}
	parts := make([][]match, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slab := util.MakeSlab(100*1024, 2048)
			for k := w * n / workers; k < (w+1)*n/workers; k++ {
				if m, ok := p.matchItem(item(k), p.terms, slab); ok {
					parts[w] = append(parts[w], m)
				}
			}
		}()
	}
	wg.Wait()
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

// matchItem matches every space-separated term of the query, in any order.
// Terms are case-insensitive unless they have an upper-case letter.
// Only the score is worked out here; the matched runes, which only the
// rows drawn need, are found by positions.
func (p *Picker) matchItem(i int, terms []term, slab *util.Slab) (match, bool) {
	m := match{item: i}
	for _, t := range terms {
		res, _ := algo.FuzzyMatchV2(t.caseSensitive, true, true, &p.chars[i], t.pat, false, slab)
		if res.Start < 0 {
			return m, false
		}
		m.score += res.Score
	}
	return m, true
}

// positions are the runes of item i the query matched, to highlight.
func (p *Picker) positions(i int) []int {
	var out []int
	for _, t := range p.terms {
		res, pos := algo.FuzzyMatchV2(t.caseSensitive, true, true, &p.chars[i], t.pat, true, nil)
		if res.Start >= 0 && pos != nil {
			out = append(out, *pos...)
		}
	}
	return out
}

// term is one space-separated term of the query, ready to match.
type term struct {
	caseSensitive bool
	pat           []rune
}

func terms(query string) []term {
	var out []term
	for _, f := range strings.Fields(query) {
		cs, pat := pattern(f)
		out = append(out, term{cs, pat})
	}
	return out
}

// Outcome says what a key did to the picker.
type Outcome int

const (
	Stay Outcome = iota
	Close
	Choose
	// Expand asks for the children of the selected Lazy item.
	Expand
)

// Key handles one key press.
func (p *Picker) Key(k string) Outcome {
	if p.Checkable {
		switch k {
		case "tab":
			if p.cursor < len(p.matches) {
				i := p.matches[p.cursor].item
				p.checks[i] = !p.checks[i]
				p.move(1)
			}
			return Stay
		case "ctrl+a":
			p.toggleAll()
			return Stay
		case "enter":
			return Choose
		}
	}
	if p.Tree && len(p.query) == 0 {
		switch k {
		case "right":
			if p.treeKey(true) {
				return Expand
			}
			return Stay
		case "left":
			p.treeKey(false)
			return Stay
		}
	}
	switch k {
	case "esc", "ctrl+c":
		return Close
	case "enter":
		if _, ok := p.Selected(); ok || p.FreeText {
			return Choose
		}
	case "up", "ctrl+p", "shift+tab", "ctrl+k":
		p.move(-1)
	case "down", "ctrl+n", "tab", "ctrl+j":
		p.move(1)
	case "pgup", "ctrl+u": // by a page, as Helix's picker, but stopping at the ends
		p.page(-p.pageSize())
	case "pgdown", "ctrl+d":
		p.page(p.pageSize())
	case "home":
		p.cursor = 0
	case "end":
		p.cursor = max(len(p.matches)-1, 0)
	case "left", "ctrl+b":
		p.at = max(p.at-1, 0)
	case "right", "ctrl+f":
		p.at = min(p.at+1, len(p.query))
	case "alt+left", "ctrl+left", "alt+b":
		p.at = wordStart(p.query, p.at)
	case "alt+right", "ctrl+right", "alt+f":
		p.at = wordEnd(p.query, p.at)
	case "ctrl+e":
		p.at = len(p.query)
	case "backspace":
		if p.at > 0 {
			p.cut(p.at-1, p.at)
		}
	case "delete", "ctrl+delete":
		if p.at < len(p.query) {
			p.cut(p.at, p.at+1)
		}
	case "ctrl+w", "alt+backspace":
		p.cut(wordStart(p.query, p.at), p.at)
	case "space":
		p.insert(' ')
	default:
		if r := []rune(k); len(r) == 1 {
			p.insert(r[0])
		}
	}
	return Stay
}

func (p *Picker) move(d int) {
	if len(p.matches) == 0 {
		return
	}
	p.cursor = (p.cursor + d%len(p.matches) + len(p.matches)) % len(p.matches)
}

// page moves by d items without wrapping: paging past the last item stops
// on it, so a page key never jumps back to the top.
func (p *Picker) page(d int) {
	if len(p.matches) == 0 {
		return
	}
	p.cursor = min(max(p.cursor+d, 0), len(p.matches)-1)
}

// Styles of a picker.
var (
	styleBox, styleTitle, styleCount, styleCursor, styleMatch, styleMatchSel lipgloss.Style
)

func init() {
	SetColors(lipgloss.Color("#565f89"), lipgloss.Color("#3b4261"), lipgloss.Color("#ff9e64"))
}

// SetColors themes pickers: the border and count, the line under the
// cursor, and the matched characters.
func SetColors(muted, cursor, match color.Color) {
	styleBox = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(muted).Padding(0, 1)
	styleTitle = lipgloss.NewStyle().Bold(true)
	styleCount = lipgloss.NewStyle().Foreground(muted)
	styleCursor = lipgloss.NewStyle().Background(cursor)
	styleMatch = lipgloss.NewStyle().Foreground(match).Bold(true)
	styleMatchSel = styleMatch.Background(cursor)
}

// View draws the picker as a box of the given outer size. It returns the
// box and the column of the cursor in its query line, relative to the box.
func (p *Picker) View(width, height int) (string, int) {
	inner := max(width-4, 10) // border and padding
	rows := max(height-5, 1)  // border, title, query, separator
	p.pageRows = rows
	var b strings.Builder

	count := fmt.Sprintf("%d/%d", len(p.matches), len(p.items))
	if p.Checkable {
		count = fmt.Sprintf("%d checked  %s", len(p.Checked()), count)
	}
	if p.Loading {
		count = "loading…"
	}
	// A long title (a folder's path) keeps its end, leaving room for the count.
	name := text.VisibleControls(p.Title)
	if room := inner - len(count) - 1; room > 1 {
		name = text.FitEnd(name, room)
	}
	title := styleTitle.Render(name)
	b.WriteString(title + strings.Repeat(" ", max(inner-lipgloss.Width(title)-len(count), 1)) + styleCount.Render(count) + "\n")
	b.WriteString("> " + text.VisibleControls(string(p.query)) + "\n")
	b.WriteString(styleCount.Render(strings.Repeat("─", inner)))

	first := 0
	if p.cursor >= rows {
		first = p.cursor - rows + 1
	}
	for i := first; i < len(p.matches) && i < first+rows; i++ {
		b.WriteString("\n")
		b.WriteString(p.row(p.matches[i], inner, i == p.cursor))
	}
	for i := len(p.matches) - first; i < rows; i++ {
		b.WriteString("\n")
	}
	box := styleBox.Width(width).Render(b.String())
	return box, 2 + 2 + uniseg.StringWidth(text.VisibleControls(string(p.query[:p.at])))
}

// row draws one label, cut to width, with its matched runes highlighted.
func (p *Picker) row(m match, width int, selected bool) string {
	matched := map[int]bool{}
	for _, pos := range p.positions(m.item) {
		matched[pos] = true
	}
	plain, hi := lipgloss.NewStyle(), styleMatch
	if selected {
		plain, hi = styleCursor, styleMatchSel
	}
	var b strings.Builder
	w := 0
	if p.Checkable {
		box := "[ ] "
		if p.checks[m.item] {
			box = "[x] "
		}
		b.WriteString(plain.Render(box))
		w += 4
	}
	if p.Tree && len(p.query) == 0 {
		it := p.items[m.item]
		mark := "  "
		if p.hasChildren(m.item) {
			mark = "▸ "
			if p.open[m.item] {
				mark = "▾ "
			}
		}
		prefix := strings.Repeat("  ", it.Depth) + mark
		b.WriteString(plain.Render(prefix))
		w += uniseg.StringWidth(prefix)
	}
	for i, r := range []rune(p.items[m.item].Label) {
		g := text.VisibleControls(string(r))
		rw := uniseg.StringWidth(g)
		if w+rw > width {
			break
		}
		st := plain
		if matched[i] {
			st = hi
		}
		b.WriteString(st.Render(g))
		w += rw
	}
	if selected && w < width {
		b.WriteString(plain.Render(strings.Repeat(" ", width-w)))
	}
	return b.String()
}

// Score matches query against s as the picker matches one term: fuzzy,
// case-insensitive unless query has an upper-case letter. An empty query
// matches everything with score 0.
func Score(query, s string) (int, bool) { return Scorer(query)(s) }

// Scorer is Score for one query and many strings: the query is read
// once, and the matcher reuses its memory, which in a list of 50,000
// completions is most of the work.
func Scorer(query string) func(s string) (int, bool) {
	initAlgo.Do(func() { algo.Init("default") })
	if query == "" {
		return func(string) (int, bool) { return 0, true }
	}
	caseSensitive, pat := pattern(query)
	slab := util.MakeSlab(100*1024, 2048)
	return func(s string) (int, bool) {
		chars := util.ToChars([]byte(s))
		res, _ := algo.FuzzyMatchV2(caseSensitive, true, true, &chars, pat, false, slab)
		return res.Score, res.Start >= 0
	}
}

// pageSize is how far ctrl+u and ctrl+d move: the rows shown, or 10
// before the picker was drawn.
func (p *Picker) pageSize() int {
	if p.pageRows > 0 {
		return p.pageRows
	}
	return 10
}

// Columns lays rows of fields out as a table: every field but the last
// padded to its column's widest, two spaces apart, so labels line up as
// in Helix's pickers. Empty fields at a row's end are left out.
func Columns(rows [][]string) []string {
	var widths []int
	for _, r := range rows {
		for i, f := range r {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], lipgloss.Width(f))
		}
	}
	out := make([]string, len(rows))
	for n, r := range rows {
		last := len(r) - 1
		for last > 0 && r[last] == "" {
			last--
		}
		var b strings.Builder
		for i := 0; i <= last; i++ {
			b.WriteString(r[i])
			if i < last {
				b.WriteString(strings.Repeat(" ", widths[i]-lipgloss.Width(r[i])+2))
			}
		}
		out[n] = b.String()
	}
	return out
}

// wordStart is where the word before at starts, past the spaces before
// it.
func wordStart(q []rune, at int) int {
	for at > 0 && q[at-1] == ' ' {
		at--
	}
	for at > 0 && q[at-1] != ' ' {
		at--
	}
	return at
}

// wordEnd is where the word after at ends.
func wordEnd(q []rune, at int) int {
	for at < len(q) && q[at] == ' ' {
		at++
	}
	for at < len(q) && q[at] != ' ' {
		at++
	}
	return at
}
