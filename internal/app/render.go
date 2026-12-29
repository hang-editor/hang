package app

import (
	"code.knabel.dev/zirric-lang/hang/internal/diff"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/keys"
	"code.knabel.dev/zirric-lang/hang/internal/syntax"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// The built-in theme. Themes become configurable with the Zirric config.
var (
	stylePlain          = lipgloss.NewStyle()
	styleSelection      = lipgloss.NewStyle().Background(lipgloss.Color("#3b4261"))
	styleCursor         = lipgloss.NewStyle().Background(lipgloss.Color("#a0a8cd")).Foreground(lipgloss.Color("#1a1b26"))
	styleSecondary      = lipgloss.NewStyle().Background(lipgloss.Color("#6b7089")).Foreground(lipgloss.Color("#1a1b26"))
	styleGutter         = lipgloss.NewStyle().Foreground(lipgloss.Color("#565f89"))
	styleAdded          = lipgloss.NewStyle().Foreground(lipgloss.Color("#9ece6a"))
	styleModified       = lipgloss.NewStyle().Foreground(lipgloss.Color("#e0af68"))
	styleDeleted        = lipgloss.NewStyle().Foreground(lipgloss.Color("#f7768e"))
	styleGutterCurrent  = lipgloss.NewStyle().Foreground(lipgloss.Color("#c0caf5"))
	styleStatus         = lipgloss.NewStyle().Background(lipgloss.Color("#292e42")).Foreground(lipgloss.Color("#c0caf5"))
	styleStatusInactive = lipgloss.NewStyle().Background(lipgloss.Color("#1f2335")).Foreground(lipgloss.Color("#737aa2"))
	styleBorder         = lipgloss.NewStyle().Foreground(lipgloss.Color("#3b4261"))
	styleHint           = lipgloss.NewStyle().Foreground(lipgloss.Color("#565f89")).Italic(true)
	styleJumpLabel      = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff007c")).Bold(true)
	styleError          = lipgloss.NewStyle().Foreground(lipgloss.Color("#f7768e"))
	stylePopup          = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#565f89")).Padding(0, 1)
	stylePopupTitle     = lipgloss.NewStyle().Bold(true)
	stylePopupKey       = lipgloss.NewStyle().Foreground(lipgloss.Color("#7aa2f7"))
	modeStyles          = map[string]lipgloss.Style{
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
	m.layout()
	lines, cur := m.renderNode(m.root)
	lines = append(lines, m.renderBottom())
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
	} else if m.comp != nil && m.comp.b == m.b && cur != nil {
		menu := m.renderCompletion(min(m.width, 60))
		mw, mh := lipgloss.Width(menu), lipgloss.Height(menu)
		t := m.b.ed.Text()
		typed := lipgloss.Width(t.Slice(m.comp.start, m.b.ed.Selection().PrimaryRange().Cursor(t)))
		x := max(min(cur.X-typed-1, m.width-mw), 0) // the labels line up with the word
		y := cur.Y + 1
		if y+mh > m.height-1 {
			y = max(cur.Y-mh, 0)
		}
		layers := []*lipgloss.Layer{lipgloss.NewLayer(base), lipgloss.NewLayer(menu).X(x).Y(y).Z(1)}
		// The selected item's documentation goes right of the menu, or
		// left of it when there is more room there.
		if right, left := m.width-(x+mw), x; max(right, left) >= 20 {
			room := max(right, left)
			if doc := m.renderCompletionDoc(min(room, 60), min(m.height-1, 15)); doc != "" {
				dx := x + mw
				if right < left {
					dx = x - lipgloss.Width(doc)
				}
				dy := min(y, max(m.height-1-lipgloss.Height(doc), 0))
				layers = append(layers, lipgloss.NewLayer(doc).X(dx).Y(dy).Z(1))
			}
		}
		if sig := m.signatureLayer(cur); sig != nil && y > cur.Y {
			layers = append(layers, sig)
		}
		content = lipgloss.NewCompositor(layers...).Render()
	} else if sig := m.signatureLayer(cur); sig != nil {
		content = lipgloss.NewCompositor(lipgloss.NewLayer(base), sig).Render()
	} else if m.hover != "" && cur != nil {
		box := renderHover(m.hover, min(m.width-2, 80), max(m.height/2, 5))
		bw, bh := lipgloss.Width(box), lipgloss.Height(box)
		x := max(min(cur.X, m.width-bw), 0)
		y := cur.Y + 1 // below the cursor, or above when it does not fit
		if y+bh > m.height-1 {
			y = max(cur.Y-bh, 0)
		}
		content = lipgloss.NewCompositor(lipgloss.NewLayer(base), lipgloss.NewLayer(box).X(x).Y(y).Z(1)).Render()
	} else if sub := m.b.ed.PendingSubmap(); sub != nil {
		popup := renderPopup(sub, m.height-2)
		x := max(m.width-lipgloss.Width(popup), 0)
		y := max(m.height-2-lipgloss.Height(popup), 0)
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

func gutterWidth(b *buffer) int {
	w := max(len(strconv.Itoa(b.ed.Text().LenLines())), 3) + 1
	if len(b.docs) > 0 {
		w++ // the diagnostics column
	}
	return w
}

// severityStyles color diagnostic signs; diagnosticUnderlines mark their
// text.
var (
	severityColors = map[editor.Severity]string{
		editor.SeverityError: "#f7768e", editor.SeverityWarning: "#e0af68",
		editor.SeverityInfo: "#0db9d7", editor.SeverityHint: "#1abc9c",
	}
	severitySigns = map[editor.Severity]string{
		editor.SeverityError: "●", editor.SeverityWarning: "▲", editor.SeverityInfo: "■", editor.SeverityHint: "◆",
	}
)

func severityStyle(s editor.Severity) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(severityColors[s]))
}

// diagnosticsIn returns the diagnostics touching [from, to), and the most
// severe one's severity, 0 if none.
func diagnosticsIn(ds []editor.Diagnostic, from, to int) ([]editor.Diagnostic, editor.Severity) {
	var out []editor.Diagnostic
	worst := editor.Severity(0)
	for _, d := range ds {
		if d.From > to || d.To < from || (d.From == to && d.From != d.To) {
			continue
		}
		out = append(out, d)
		if worst == 0 || d.Severity < worst {
			worst = d.Severity
		}
	}
	return out, worst
}

// renderNode draws a part of the layout as rows of its exact size, and
// returns the screen position of the focused window's cursor.
func (m *Model) renderNode(n *node) ([]string, *tea.Cursor) {
	if w := n.win; w != nil {
		lines, cur := m.renderText(w)
		lines = append(lines, m.renderStatus(w, w == m.win))
		if w != m.win || cur == nil {
			return lines, nil
		}
		cur.X += w.x
		cur.Y += w.y
		return lines, cur
	}
	var out []string
	var cur *tea.Cursor
	for i, c := range n.children {
		lines, cc := m.renderNode(c)
		if cc != nil {
			cur = cc
		}
		if !n.vertical {
			out = append(out, lines...)
			continue
		}
		width := nodeWidth(c)
		if i == 0 {
			out = make([]string, len(lines))
		}
		for y := range out {
			l := ""
			if y < len(lines) {
				l = lines[y]
			}
			if i > 0 {
				out[y] += styleBorder.Render("│")
			}
			out[y] += pad(l, width)
		}
	}
	return out, cur
}

// nodeWidth is the width of a part of the layout.
func nodeWidth(n *node) int {
	if n.win != nil {
		return n.win.w
	}
	if !n.vertical {
		return nodeWidth(n.children[0])
	}
	w := len(n.children) - 1
	for _, c := range n.children {
		w += nodeWidth(c)
	}
	return w
}

// pad fills a styled line with spaces to width.
func pad(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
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
func (m *Model) renderText(win *window) ([]string, *tea.Cursor) {
	t := win.b.ed.Text()
	sel := win.b.ed.ViewSelection(win.id)
	primary := sel.PrimaryRange().Cursor(t)
	primaryLine := t.ByteToLine(primary)
	cursors := map[int]bool{}
	for _, r := range sel.Ranges {
		cursors[r.Cursor(t)] = true
	}
	gw := gutterWidth(win.b)
	textWidth := max(win.w-gw, 0)
	height := max(win.h-1, 1)
	var cur *tea.Cursor

	marks := changeMarks(win.b.ed.Diff(), win.top, win.top+height)
	// g w's labels replace the graphemes they sit on, in the focused window.
	var labels map[int]string
	if win == m.win {
		for _, l := range win.b.ed.JumpLabels() {
			if labels == nil {
				labels = map[int]string{}
			}
			labels[l.Pos] = l.Text
		}
	}
	lines := make([]string, 0, height)
	for y := 0; y < height; y++ {
		line := win.top + y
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
		start, end := t.LineStart(line), t.LineStart(line+1)
		lineDiags, worst := diagnosticsIn(win.b.ed.Diagnostics(), start, max(end-1, start))
		numWidth := gw - 1
		if len(win.b.docs) > 0 {
			numWidth--
			if worst != 0 {
				sign := severityStyle(worst)
				r.add(severitySigns[worst], &sign, 1)
			} else {
				r.add(" ", gs, 1)
			}
		}
		r.add(fmt.Sprintf("%*d", numWidth, line+1), gs, numWidth)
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

		ranges := rangesIn(sel, start, max(end, start+1))
		spans, sem := win.b.hl.In(start, end), win.b.sem.In(start, end)
		classAt := func(p int) syntax.Class {
			// The server's classes win over the lexer's.
			for len(sem) > 0 && sem[0].To <= p {
				sem = sem[1:]
			}
			if len(sem) > 0 && sem[0].From <= p {
				return sem[0].Class
			}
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
		to := end // the last line has no line break to draw hints before
		if line < t.LenLines()-1 {
			to = end - 1
		}
		lineHints := m.lineHints(win.b, start, to)
		// draw puts a grapheme of width w at col, clipped to the window.
		draw := func(g string, st *lipgloss.Style, w int) bool {
			switch {
			case col+w <= win.left:
			case col < win.left: // a wide grapheme cut by the left edge
				r.add(strings.Repeat(" ", col+w-win.left), st, col+w-win.left)
			case col-win.left+w > textWidth:
				return false
			default:
				r.add(g, st, w)
			}
			col += w
			return true
		}
		// put draws text that is not part of the document.
		put := func(s string, st *lipgloss.Style) bool {
			state := -1
			for len(s) > 0 {
				var g string
				var w int
				g, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
				if !draw(g, st, max(w, 1)) {
					return false
				}
			}
			return true
		}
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
			if sev := severityAt(lineDiags, p); sev != 0 {
				u := st.UnderlineStyle(lipgloss.UnderlineCurly).UnderlineColor(lipgloss.Color(severityColors[sev]))
				st = &u
			}
			for len(lineHints) > 0 && lineHints[0].at <= p {
				if !put(lineHints[0].label, hintStyle(lineHints[0])) {
					return false
				}
				lineHints = lineHints[1:]
			}
			if p == primary {
				cur = tea.NewCursor(gw+col-win.left, y)
			}
			if l, ok := labels[p]; ok {
				return draw(l+strings.Repeat(" ", max(w-1, 0)), &styleJumpLabel, w)
			}
			return draw(g, st, w)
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
				w = editor.TabStop(col, win.b.ed.TabWidth())
				g = strings.Repeat(" ", w)
			default:
				w = max(w, 1)
			}
			if !cell(p, g, w) {
				break
			}
		}
		for _, h := range lineHints { // at the end of the text
			if !put(h.label, hintStyle(h)) {
				break
			}
		}
		if ls := win.b.lenses.on(start, max(end, start+1)); len(ls) > 0 && win.b.lenses.version == win.b.ed.Version() {
			put(lensLabel(ls), &styleHint)
		}
		if end == t.Len() && line == t.LenLines()-1 && cursors[t.Len()] {
			cell(t.Len(), " ", 1) // a cursor past the last character
		}
		lines = append(lines, r.String())
	}
	if cur != nil && (cur.X < gw || cur.X >= win.w) {
		cur = nil
	}
	return lines, cur
}

// severityAt is the worst severity of the diagnostics covering p.
func severityAt(ds []editor.Diagnostic, p int) editor.Severity {
	worst := editor.Severity(0)
	for _, d := range ds {
		if d.From <= p && p < d.To && (worst == 0 || d.Severity < worst) {
			worst = d.Severity
		}
	}
	return worst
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

func (m *Model) renderStatus(w *window, focused bool) string {
	mode := w.b.ed.Mode().Name
	label, ok := modeLabels[mode]
	if !ok {
		label = strings.ToUpper(mode)
	}
	ms, ok := modeStyles[mode]
	if !ok {
		ms = modeStyles["normal"]
	}
	name := w.b.name()
	if len(m.bufs) > 1 {
		for i, b := range m.bufs {
			if b == w.b {
				name = fmt.Sprintf("%s (%d/%d)", name, i+1, len(m.bufs))
			}
		}
	}
	if w.b.ed.Modified(w.b.saved) {
		name += " [+]"
	}
	t := w.b.ed.Text()
	sel := w.b.ed.ViewSelection(w.id)
	pos := sel.PrimaryRange().Cursor(t)
	line := t.ByteToLine(pos)
	right := ""
	if focused {
		right = strings.Join(w.b.ed.PendingKeys(), " ")
		if m.busy != "" {
			right += "  [plugin running]"
		}
	}
	if errs, warns := countDiagnostics(w.b.ed.Diagnostics()); errs+warns > 0 {
		right += fmt.Sprintf("  ●%d ▲%d", errs, warns)
	}
	if sel.Len() > 1 {
		right += fmt.Sprintf("  %d/%d sels", sel.Primary+1, sel.Len())
	}
	right += fmt.Sprintf("  %d:%d ", line+1, editor.VisualColumn(t, pos, w.b.ed.TabWidth())+1)

	// A long name loses its start, so the file name and markers stay.
	modeWidth := 0
	if focused {
		modeWidth = len(label) + 2
	}
	if room := w.w - modeWidth - 1 - lipgloss.Width(right) - 1; uniseg.StringWidth(name) > room {
		name = "…" + tail(name, max(room-1, 0))
	}
	st := styleStatus
	left := ms.Render(" "+label+" ") + st.Render(" "+name)
	if !focused {
		st = styleStatusInactive
		left = st.Render(" " + name)
	}
	gap := w.w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	status := left + st.Render(strings.Repeat(" ", gap)+right)
	if lipgloss.Width(status) > w.w {
		status = ansi.Truncate(status, w.w, "")
	}
	return status
}

func countDiagnostics(ds []editor.Diagnostic) (errs, warns int) {
	for _, d := range ds {
		switch d.Severity {
		case editor.SeverityError:
			errs++
		case editor.SeverityWarning:
			warns++
		}
	}
	return
}

// diagnosticAtCursor returns the message of the most severe diagnostic
// under the primary cursor, styled, or "".
func (m *Model) diagnosticAtCursor() string {
	t := m.b.ed.Text()
	pos := m.b.ed.Selection().PrimaryRange().Cursor(t)
	var best *editor.Diagnostic
	for i, d := range m.b.ed.Diagnostics() {
		if d.From <= pos && (pos < d.To || pos == d.From) && (best == nil || d.Severity < best.Severity) {
			best = &m.b.ed.Diagnostics()[i]
		}
	}
	if best == nil {
		return ""
	}
	msg := oneLine(best.Message)
	if best.Source != "" {
		msg = best.Source + ": " + msg
	}
	st := severityStyle(best.Severity)
	return ansi.Truncate(st.Render(severitySigns[best.Severity]+" "+msg), m.width, "…")
}

func (m *Model) renderBottom() string {
	switch {
	case m.promptLine() != "":
		return m.promptLine()
	case m.isError:
		return styleError.Render(m.message)
	case m.message == "":
		if d := m.diagnosticAtCursor(); d != "" {
			return d
		}
		if p := m.progressLine(); p != "" {
			return styleStatusInactive.Render(p)
		}
		return ""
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

// tail returns the end of s that is at most width cells wide.
func tail(s string, width int) string {
	g := uniseg.NewGraphemes(s)
	var parts []string
	for g.Next() {
		parts = append(parts, g.Str())
	}
	w, i := 0, len(parts)
	for i > 0 {
		gw := uniseg.StringWidth(parts[i-1])
		if w+gw > width {
			break
		}
		w += gw
		i--
	}
	return strings.Join(parts[i:], "")
}

// hintStyle draws a swatch in its color and an inlay hint dimmed.
func hintStyle(h hint) *lipgloss.Style {
	if h.color == "" {
		return &styleHint
	}
	st := lipgloss.NewStyle().Foreground(lipgloss.Color(h.color))
	return &st
}
