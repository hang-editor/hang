package app

import (
	"code.knabel.dev/zirric-lang/hang/internal/diff"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/rivo/uniseg"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/keys"
	"code.knabel.dev/zirric-lang/hang/internal/syntax"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// The built-in theme. Themes become configurable with the Zirric config.
var (
	stylePlain         = lipgloss.NewStyle()
	styleSelection     = lipgloss.NewStyle().Background(lipgloss.Color("#3b4261"))
	styleCursor        = lipgloss.NewStyle().Background(lipgloss.Color("#a0a8cd")).Foreground(lipgloss.Color("#1a1b26"))
	styleSecondary     = lipgloss.NewStyle().Background(lipgloss.Color("#6b7089")).Foreground(lipgloss.Color("#1a1b26"))
	styleGutter        = lipgloss.NewStyle().Foreground(lipgloss.Color("#565f89"))
	styleAdded         = lipgloss.NewStyle().Foreground(lipgloss.Color("#9ece6a"))
	styleModified      = lipgloss.NewStyle().Foreground(lipgloss.Color("#e0af68"))
	styleDeleted       = lipgloss.NewStyle().Foreground(lipgloss.Color("#f7768e"))
	styleGutterCurrent = lipgloss.NewStyle().Foreground(lipgloss.Color("#c0caf5"))
	styleStatus        = lipgloss.NewStyle().Background(lipgloss.Color("#292e42")).Foreground(lipgloss.Color("#c0caf5"))
	styleError         = lipgloss.NewStyle().Foreground(lipgloss.Color("#f7768e"))
	stylePopup         = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#565f89")).Padding(0, 1)
	stylePopupTitle    = lipgloss.NewStyle().Bold(true)
	stylePopupKey      = lipgloss.NewStyle().Foreground(lipgloss.Color("#7aa2f7"))
	modeStyles         = map[string]lipgloss.Style{
		"normal": lipgloss.NewStyle().Background(lipgloss.Color("#7aa2f7")).Foreground(lipgloss.Color("#1a1b26")).Bold(true),
		"insert": lipgloss.NewStyle().Background(lipgloss.Color("#9ece6a")).Foreground(lipgloss.Color("#1a1b26")).Bold(true),
		"select": lipgloss.NewStyle().Background(lipgloss.Color("#ff9e64")).Foreground(lipgloss.Color("#1a1b26")).Bold(true),
	}
	modeLabels = map[string]string{"normal": "NOR", "insert": "INS", "select": "SEL"}

	// syntaxColors are the foregrounds of the syntax classes.
	syntaxColors = map[syntax.Class]string{
		syntax.Keyword: "#bb9af7", syntax.Type: "#2ac3de", syntax.Function: "#7aa2f7",
		syntax.Variable: "#c0caf5", syntax.Constant: "#ff9e64", syntax.String: "#9ece6a",
		syntax.Escape: "#89ddff", syntax.Number: "#ff9e64", syntax.Comment: "#565f89",
		syntax.Operator: "#89ddff", syntax.Punctuation: "#a9b1d6", syntax.Attribute: "#e0af68",
		syntax.Namespace: "#7dcfff", syntax.Tag: "#f7768e", syntax.Invalid: "#f7768e",
	}
)

// Cell layers: what a cell is besides its syntax class.
const (
	layerPlain = iota
	layerSelection
	layerCursor
	layerSecondary
	numLayers
)

// cellStyles combine each layer with each syntax class. Cursors keep their
// own colors so they stay visible on any text.
var cellStyles = func() (t [numLayers][syntax.NumClasses]lipgloss.Style) {
	for c := syntax.Class(0); c < syntax.NumClasses; c++ {
		plain := stylePlain
		if col, ok := syntaxColors[c]; ok {
			plain = plain.Foreground(lipgloss.Color(col))
		}
		if c == syntax.Comment {
			plain = plain.Italic(true)
		}
		t[layerPlain][c] = plain
		t[layerSelection][c] = plain.Background(styleSelection.GetBackground())
		t[layerCursor][c] = styleCursor
		t[layerSecondary][c] = styleSecondary
	}
	return t
}()

func (m *Model) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}
	lines, cur := m.renderText()
	lines = append(lines, m.renderStatus(), m.renderBottom())
	base := strings.Join(lines, "\n")

	content := base
	var pickerCursor *tea.Cursor
	if m.picker != nil {
		w, h := min(m.width-4, 100), min(m.height-4, 30)
		box, col := m.picker.View(w, h)
		x, y := (m.width-lipgloss.Width(box))/2, (m.height-1-lipgloss.Height(box))/2
		content = lipgloss.NewCompositor(lipgloss.NewLayer(base), lipgloss.NewLayer(box).X(x).Y(y).Z(1)).Render()
		pickerCursor = tea.NewCursor(x+col, y+2)
		pickerCursor.Shape = tea.CursorBar
	} else if sub := m.b.ed.PendingSubmap(); sub != nil {
		popup := renderPopup(sub, m.textHeight())
		x := max(m.width-lipgloss.Width(popup), 0)
		y := max(m.textHeight()-lipgloss.Height(popup), 0)
		content = lipgloss.NewCompositor(
			lipgloss.NewLayer(base),
			lipgloss.NewLayer(popup).X(x).Y(y).Z(1),
		).Render()
		if cur != nil && cur.X >= x && cur.Y >= y && cur.Y < y+lipgloss.Height(popup) {
			cur = nil // hidden under the popup
		}
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "hang " + filepath.Base(m.b.path)
	switch {
	case pickerCursor != nil:
		v.Cursor = pickerCursor
	case m.promptLine() != "":
		v.Cursor = tea.NewCursor(uniseg.StringWidth(m.promptLine()), m.height-1)
		v.Cursor.Shape = tea.CursorBar
	case cur != nil:
		v.Cursor = cur
		switch m.b.ed.Mode().Cursor {
		case editor.Bar:
			v.Cursor.Shape = tea.CursorBar
		case editor.Underline:
			v.Cursor.Shape = tea.CursorUnderline
		}
	}
	return v
}

func (m *Model) gutterWidth() int {
	return max(len(strconv.Itoa(m.b.ed.Text().LenLines())), 3) + 1
}

// row collects the styled cells of one screen row.
type row struct {
	b     strings.Builder
	style *lipgloss.Style
	run   strings.Builder
	width int
}

func (r *row) add(s string, st *lipgloss.Style, width int) {
	if st != r.style {
		r.flush()
		r.style = st
	}
	r.run.WriteString(s)
	r.width += width
}

func (r *row) flush() {
	if r.run.Len() > 0 {
		r.b.WriteString(r.style.Render(r.run.String()))
		r.run.Reset()
	}
}

func (r *row) String() string { r.flush(); return r.b.String() }

// renderText draws the visible lines: gutter, text, selections and cursors.
// It returns the screen position of the primary cursor, if visible.
func (m *Model) renderText() ([]string, *tea.Cursor) {
	t := m.b.ed.Text()
	sel := m.b.ed.Selection()
	primary := sel.PrimaryRange().Cursor(t)
	primaryLine := t.ByteToLine(primary)
	cursors := map[int]bool{}
	for _, r := range sel.Ranges {
		cursors[r.Cursor(t)] = true
	}
	gw := m.gutterWidth()
	textWidth := max(m.width-gw, 0)
	var cur *tea.Cursor

	marks := changeMarks(m.b.ed.Diff(), m.b.top, m.b.top+m.textHeight())
	lines := make([]string, 0, m.textHeight())
	for y := 0; y < m.textHeight(); y++ {
		line := m.b.top + y
		var r row
		if line >= t.LenLines() {
			r.add(strings.Repeat(" ", gw-2)+"~", &styleGutter, gw-1)
			lines = append(lines, r.String())
			continue
		}
		gs := &styleGutter
		if line == primaryLine {
			gs = &styleGutterCurrent
		}
		r.add(fmt.Sprintf("%*d", gw-1, line+1), gs, gw-1)
		switch mark, ok := marks[line]; {
		case !ok:
			r.add(" ", gs, 1)
		case mark == diff.Added:
			r.add("▍", &styleAdded, 1)
		case mark == diff.Modified:
			r.add("▍", &styleModified, 1)
		default:
			r.add("▔", &styleDeleted, 1)
		}

		start, end := t.LineStart(line), t.LineStart(line+1)
		ranges := rangesIn(sel, start, max(end, start+1))
		spans := m.b.hl.In(start, end)
		classAt := func(p int) syntax.Class {
			for len(spans) > 0 && spans[0].To <= p {
				spans = spans[1:]
			}
			if len(spans) > 0 && spans[0].From <= p {
				return spans[0].Class
			}
			return syntax.None
		}
		s := t.Slice(start, end)
		pos, col := start, 0
		state := -1
		cell := func(p int, g string, w int) bool {
			layer := layerPlain
			switch {
			case p == primary:
				layer = layerCursor
			case cursors[p]:
				layer = layerSecondary
			case inRanges(ranges, p):
				layer = layerSelection
			}
			st := &cellStyles[layer][classAt(p)]
			if p == primary {
				cur = tea.NewCursor(gw+col-m.b.left, y)
			}
			switch {
			case col+w <= m.b.left:
			case col < m.b.left: // a wide grapheme cut by the left edge
				r.add(strings.Repeat(" ", col+w-m.b.left), st, col+w-m.b.left)
			case col-m.b.left+w > textWidth:
				return false
			default:
				r.add(g, st, w)
			}
			col += w
			return true
		}
		for len(s) > 0 {
			var g string
			var w int
			g, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
			p := pos
			pos += len(g)
			switch {
			case g == "\n" || g == "\r\n":
				g, w = " ", 1
			case g == "\t":
				w = editor.TabWidth - col%editor.TabWidth
				g = strings.Repeat(" ", w)
			default:
				w = max(w, 1)
			}
			if !cell(p, g, w) {
				break
			}
		}
		if end == t.Len() && line == t.LenLines()-1 && cursors[t.Len()] {
			cell(t.Len(), " ", 1) // a cursor past the last character
		}
		lines = append(lines, r.String())
	}
	if cur != nil && (cur.X < gw || cur.X >= m.width) {
		cur = nil
	}
	return lines, cur
}

func rangesIn(sel text.Selection, from, to int) []text.Range {
	var out []text.Range
	for _, r := range sel.Ranges {
		if r.From() < to && r.To() > from {
			out = append(out, r)
		}
	}
	return out
}

func inRanges(rs []text.Range, p int) bool {
	for _, r := range rs {
		if r.From() <= p && p < r.To() {
			return true
		}
	}
	return false
}

func (m *Model) renderStatus() string {
	mode := m.b.ed.Mode().Name
	label, ok := modeLabels[mode]
	if !ok {
		label = strings.ToUpper(mode)
	}
	ms, ok := modeStyles[mode]
	if !ok {
		ms = modeStyles["normal"]
	}
	name := m.b.name()
	if len(m.bufs) > 1 {
		for i, b := range m.bufs {
			if b == m.b {
				name = fmt.Sprintf("%s (%d/%d)", name, i+1, len(m.bufs))
			}
		}
	}
	if m.b.ed.Modified(m.b.saved) {
		name += " [+]"
	}
	t := m.b.ed.Text()
	sel := m.b.ed.Selection()
	pos := sel.PrimaryRange().Cursor(t)
	line := t.ByteToLine(pos)
	right := strings.Join(m.b.ed.PendingKeys(), " ")
	if m.busy != "" {
		right += "  [plugin running]"
	}
	if sel.Len() > 1 {
		right += fmt.Sprintf("  %d/%d sels", sel.Primary+1, sel.Len())
	}
	right += fmt.Sprintf("  %d:%d ", line+1, editor.VisualColumn(t, pos)+1)

	left := ms.Render(" "+label+" ") + styleStatus.Render(" "+name)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + styleStatus.Render(strings.Repeat(" ", gap)+right)
}

func (m *Model) renderBottom() string {
	switch {
	case m.promptLine() != "":
		return m.promptLine()
	case m.isError:
		return styleError.Render(m.message)
	default:
		return m.message
	}
}

// renderPopup lists the keys of an open submap with their help texts.
// It is at most maxHeight rows tall; keys that do not fit are cut, and a
// last row says so.
func renderPopup(sub *keys.Keymap, maxHeight int) string {
	entries := sub.Entries()
	more := 0
	if fit := max(maxHeight-3, 1); len(entries) > fit { // border and title
		more = len(entries) - (fit - 1)
		entries = entries[:fit-1]
	}
	keyWidth := 0
	for _, e := range entries {
		keyWidth = max(keyWidth, uniseg.StringWidth(e.Key))
	}
	var b strings.Builder
	b.WriteString(stylePopupTitle.Render(sub.Name))
	for _, e := range entries {
		b.WriteString("\n")
		b.WriteString(stylePopupKey.Render(fmt.Sprintf("%-*s", keyWidth, e.Key)))
		b.WriteString("  ")
		b.WriteString(helpOf(e.Binding))
	}
	if more > 0 {
		b.WriteString(fmt.Sprintf("\n… %d more", more))
	}
	return stylePopup.Render(b.String())
}

func helpOf(b keys.Binding) string {
	switch c := b.Command.(type) {
	case *editor.Motion:
		return c.Help
	case *editor.Action:
		return c.Help
	}
	if b.Submap != nil {
		return "+" + b.Submap.Name
	}
	return ""
}

// promptLine is the open prompt as shown, or "".
func (m *Model) promptLine() string {
	label, input, open := m.b.ed.Prompt()
	if !open {
		return ""
	}
	if label != ":" {
		label += " "
	}
	return label + input
}
