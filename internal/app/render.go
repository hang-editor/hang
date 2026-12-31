package app

import (
	"fmt"
	"github.com/hang-editor/hang/internal/diff"
	"image/color"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/keys"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
)

// The built-in theme. Themes become configurable with the Zirric config.
var (
	stylePlain          lipgloss.Style
	styleSelection      lipgloss.Style
	styleCursor         lipgloss.Style
	styleSecondary      lipgloss.Style
	styleGutter         lipgloss.Style
	styleAdded          lipgloss.Style
	styleModified       lipgloss.Style
	styleDeleted        lipgloss.Style
	styleGutterCurrent  lipgloss.Style
	styleStatus         lipgloss.Style
	styleStatusInactive lipgloss.Style
	styleBorder         lipgloss.Style
	styleHint           lipgloss.Style
	rulerColor          color.Color // the background of ruler columns
	cursorLineColor     color.Color // the background of lines with a cursor
	styleIndentGuide    lipgloss.Style
	styleWhitespace     lipgloss.Style
	styleJumpLabel      lipgloss.Style
	styleStartMark      lipgloss.Style
	styleStartKey       lipgloss.Style
	styleInlineValue    lipgloss.Style
	styleError          lipgloss.Style
	stylePopup          lipgloss.Style
	stylePopupTitle     lipgloss.Style
	stylePopupKey       lipgloss.Style
	modeStyles          map[string]lipgloss.Style
	modeLabels          = map[string]string{"normal": "NOR", "insert": "INS", "select": "SEL"}

	// syntaxColors are the foregrounds of the syntax classes.
	syntaxColors map[syntax.Class]string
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
var cellStyles [numLayers][syntax.NumClasses]lipgloss.Style

func makeCellStyles() (t [numLayers][syntax.NumClasses]lipgloss.Style) {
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
}

func (m *Model) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}
	m.layout()
	lines, cur := m.renderNode(m.root)
	if m.treeShown() {
		tree := m.renderTree(len(lines))
		for i := range lines {
			lines[i] = tree[i] + styleBorder.Render("│") + lines[i]
		}
	}
	if m.bufferlineShown() {
		lines = append([]string{m.renderBufferline()}, lines...)
	}
	lines = append(lines, m.renderBottom())
	base := strings.Join(lines, "\n")

	content := base
	var pickerCursor *tea.Cursor
	if row := m.promptCompletionRow(); row != "" && m.picker == nil {
		content = lipgloss.NewCompositor(lipgloss.NewLayer(base), lipgloss.NewLayer(row).X(0).Y(m.height-2).Z(1)).Render()
	} else if m.picker != nil {
		if m.previewsOf != m.picker {
			m.previews, m.previewsOf = nil, m.picker
		}
		w, h := min(m.width-4, 100), min(m.height-4, 30)
		var p *preview
		if m.width >= minPreviewWidth {
			if it, ok := m.picker.Selected(); ok {
				p = m.previewOf(it.Value)
			}
		}
		if p != nil { // the picker on the left, the preview on the right
			h = m.height - 4
			w = (m.width - 4) / 2
		}
		box, col := m.picker.View(w, h)
		bw := lipgloss.Width(box)
		total := bw
		var pv string
		if p != nil {
			pv = m.renderPreview(p, m.width-4-bw, lipgloss.Height(box))
			total += lipgloss.Width(pv)
		}
		// A box wider or taller than the window starts at its edge.
		x, y := max((m.width-total)/2, 0), max((m.height-1-lipgloss.Height(box))/2, 0)
		layers := []*lipgloss.Layer{lipgloss.NewLayer(base), lipgloss.NewLayer(box).X(x).Y(y).Z(1)}
		if p != nil {
			layers = append(layers, lipgloss.NewLayer(pv).X(x+bw).Y(y).Z(1))
		}
		content = lipgloss.NewCompositor(layers...).Render()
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
		box := renderHover(text.VisibleControls(m.hover), min(m.width-2, 80), max(m.height/2, 5))
		bw, bh := lipgloss.Width(box), lipgloss.Height(box)
		x := max(min(cur.X, m.width-bw), 0)
		y := cur.Y + 1 // below the cursor, or above when it does not fit
		if y+bh > m.height-1 {
			y = max(cur.Y-bh, 0)
		}
		content = lipgloss.NewCompositor(lipgloss.NewLayer(base), lipgloss.NewLayer(box).X(x).Y(y).Z(1)).Render()
	} else if sub := m.b.ed.PendingSubmap(); sub != nil {
		popup := renderPopup(sub, m.width, m.height-2)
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

	v := tea.NewView(safeScreen(cropScreen(content, m.width, m.height)))
	v.AltScreen = true
	if m.mouseOn {
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.WindowTitle = "hang " + text.VisibleControls(filepath.Base(m.b.path))
	switch {
	case pickerCursor != nil:
		v.Cursor = pickerCursor
	case m.promptLine() != "":
		v.Cursor = tea.NewCursor(m.promptCursorX(), m.height-1)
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
	if c := v.Cursor; c != nil { // a tiny window must not move it off the screen
		c.X = max(min(c.X, m.width-1), 0)
		c.Y = max(min(c.Y, m.height-1), 0)
		if m.width <= 0 || m.height <= 0 {
			v.Cursor = nil // no screen to put it on
		}
	}
	if v.Cursor != nil {
		v.Cursor.Blink = m.cursorBlink // steady unless the cursor-blink option says so
	}
	return v
}

func gutterWidth(b *buffer) int {
	w := max(len(strconv.Itoa(b.ed.Text().LenLines())), 3) + 1
	if signColumn(b) {
		w++
	}
	return w
}

// signColumn reports whether the gutter has its column of signs, for
// diagnostics and breakpoints.
func signColumn(b *buffer) bool { return len(b.docs) > 0 || b.ed.HasBreakpoints() }

// stopSign marks the line where the debugged program stopped.
const stopSign = "▶"

// breakpointSign marks a line with a breakpoint; ● is an error's.
const breakpointSign = "◉"

// conditionalSign marks a breakpoint with a condition, logSign one that
// logs instead of stopping, as Helix's.
const (
	conditionalSign = "◆"
	// unverifiedSign marks a breakpoint the debugger could not set.
	unverifiedSign = "◌"
	logSign        = "▲"
)

// severityStyles color diagnostic signs; diagnosticUnderlines mark their
// text.
var (
	severityColors map[editor.Severity]string
	severitySigns  = map[editor.Severity]string{
		editor.SeverityError: "●", editor.SeverityWarning: "▲", editor.SeverityInfo: "■", editor.SeverityHint: "◆",
	}
)

func severityStyle(s editor.Severity) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(severityColors[s]))
}

// diagnosticsBelow are the diagnostics of ds that reach pos or past it,
// still in order: those a window from pos down may show, found once for
// each frame rather than looked for among all for each line.
func diagnosticsBelow(ds []editor.Diagnostic, pos int) []editor.Diagnostic {
	// Those starting at pos or after are ds from lo on; before them only
	// the few reaching into pos from above are added.
	lo := sort.Search(len(ds), func(i int) bool { return ds[i].From >= pos })
	var above []editor.Diagnostic
	for _, d := range ds[:lo] {
		if d.To >= pos {
			above = append(above, d)
		}
	}
	if above == nil {
		return ds[lo:]
	}
	return append(above, ds[lo:]...)
}

// diagnosticsIn returns the diagnostics touching [from, to), and the most
// severe one's severity, 0 if none.
func diagnosticsIn(ds []editor.Diagnostic, from, to int) ([]editor.Diagnostic, editor.Severity) {
	var out []editor.Diagnostic
	worst := editor.Severity(0)
	// ds are ordered by where they start: none after this one is in reach.
	ds = ds[:sort.Search(len(ds), func(i int) bool { return ds[i].From > to })]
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
	if win.b.term != nil {
		return m.renderTerminal(win)
	}
	t := win.b.ed.Text()
	sel := win.b.ed.ViewSelection(win.id)
	primary := sel.PrimaryRange().Cursor(t)
	primaryLine := t.ByteToLine(primary)
	var cursorLines map[int]bool
	if m.cursorLine && win == m.win {
		cursorLines = map[int]bool{}
		for _, r := range sel.Ranges {
			cursorLines[t.ByteToLine(r.Cursor(t))] = true
		}
	}
	cursors := map[int]bool{}
	for _, r := range sel.Ranges {
		cursors[r.Cursor(t)] = true
	}
	gw := gutterWidth(win.b)
	textWidth := max(win.w-gw, 0)
	height := max(win.h-1, 1)
	wrap := m.wrapWidth(win)
	var cur *tea.Cursor

	marks := changeMarks(win.b.ed.Diff(), win.top, win.top+height)
	diags := diagnosticsBelow(win.b.ed.Diagnostics(), t.LineStart(min(win.top, t.LenLines()-1)))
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
	left := win.left
	if wrap > 0 {
		left = 0
	}
	rulers, lastRuler := m.rulerColumns(win, left)
	lines := make([]string, 0, height)
	skip := 0 // rows of the top line above the window
	if wrap > 0 {
		skip = win.topRow
	}
	for line := win.top; len(lines) < height; line++ {
		if line < t.LenLines() && win.b.ed.Hidden(line) {
			continue // folded away
		}
		if line >= t.LenLines() {
			var r row
			r.add(strings.Repeat(" ", gw-2)+"~", &styleGutter, gw-1)
			for c := -1; c < min(lastRuler, textWidth); c++ { // the gutter's last cell, then text
				st := &stylePlain
				if rulers[c] {
					st = rulerStyle(st)
				}
				r.add(" ", st, 1)
			}
			lines = append(lines, r.String())
			continue
		}
		rows, cx, cy := m.renderLine(win, line, lineContext{
			primary: primary, primaryLine: primaryLine, cursors: cursors, sel: sel,
			gw: gw, textWidth: textWidth, wrap: wrap, marks: marks, labels: labels,
			rulers: rulers, lastRuler: lastRuler,
			from: skip, until: skip + height - len(lines),
			relative:    m.lineNumber == "relative" && win == m.win && !win.b.ed.Mode().Insert,
			cursorLines: cursorLines,
			diags:       diags,
		})
		if cy >= skip && cx >= 0 {
			if y := len(lines) + cy - skip; y < height {
				cur = tea.NewCursor(cx, y)
			}
		}
		for _, r := range rows[min(skip, len(rows)):] {
			if len(lines) < height {
				lines = append(lines, r)
			}
		}
		skip = 0
	}
	if cur != nil && (cur.X < gw || cur.X >= win.w) {
		cur = nil
	}
	if m.showsStart(win) {
		m.drawStart(lines, gw, textWidth)
	}
	return lines, cur
}

// lineContext is what renderLine needs of the window being drawn.
type lineContext struct {
	primary, primaryLine int
	cursors              map[int]bool
	sel                  text.Selection
	gw, textWidth, wrap  int
	rulers               map[int]bool // screen columns of the text
	lastRuler            int
	marks                map[int]diff.Kind
	labels               map[int]string
	// relative numbers lines by their distance from the primary cursor's.
	relative bool
	// cursorLines are the lines with a cursor, highlighted (cursorline).
	cursorLines map[int]bool
	// from and until are the rows of the line the window shows: rows
	// before from are left empty, and drawing stops at until (0: all).
	from, until int
	// diags are the diagnostics from the window's top line on.
	diags []editor.Diagnostic
}

// renderLine draws a line of a window: one row, or with soft wrap one
// per row of its layout. It returns where the primary cursor is in them,
// or -1.
func (m *Model) renderLine(win *window, line int, c lineContext) (rows []string, curX, curY int) {
	t := win.b.ed.Text()
	curX, curY = -1, -1
	gw, textWidth := c.gw, c.textWidth
	left := win.left
	if c.wrap > 0 {
		left = 0
	}
	var r row
	gs := &styleGutter
	if line == c.primaryLine {
		gs = &styleGutterCurrent
	}
	start, end := t.LineStart(line), t.LineStart(line+1)
	onCursorLine := c.cursorLines[line]
	lineDiags, worst := diagnosticsIn(c.diags, start, max(end-1, start))
	numWidth := gw - 1
	if signColumn(win.b) {
		numWidth--
		if m.isStopLine(win.b, line) {
			r.add(stopSign, &styleModified, 1)
		} else if bp, ok := win.b.ed.BreakpointOn(line); ok {
			sign := breakpointSign
			switch {
			case m.isUnverified(win.b, line):
				sign = unverifiedSign
			case bp.Log != "":
				sign = logSign
			case bp.Condition != "" || bp.Hits != "":
				sign = conditionalSign
			}
			r.add(sign, &styleError, 1)
		} else if worst != 0 {
			sign := severityStyle(worst)
			r.add(severitySigns[worst], &sign, 1)
		} else {
			r.add(" ", gs, 1)
		}
	}
	number := line + 1
	if c.relative && line != c.primaryLine {
		number = shownLinesBetween(win.b.ed, line, c.primaryLine)
	}
	r.add(fmt.Sprintf("%*d", numWidth, number), gs, numWidth)
	switch mark, ok := c.marks[line]; {
	case !ok:
		r.add(" ", gs, 1)
	case mark == diff.Added:
		r.add("▍", &styleAdded, 1)
	case mark == diff.Modified:
		r.add("▍", &styleModified, 1)
	default:
		r.add("▔", &styleDeleted, 1)
	}

	ranges := rangesIn(c.sel, start, max(end, start+1))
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
	col := 0
	to := end // the last line has no line break to draw hints before
	if line < t.LenLines()-1 {
		to = end - 1
	}
	// A soft-wrapped line's hints and lenses are in its layout.
	var lineHints []hint
	if c.wrap == 0 {
		lineHints = m.lineHints(win.b, start, to)
	}
	// draw puts a grapheme of width w at col, clipped to the window.
	draw := func(g string, st *lipgloss.Style, w int) bool {
		switch {
		case col+w <= left:
		case col < left: // a wide grapheme cut by the left edge
			r.add(strings.Repeat(" ", col+w-left), st, col+w-left)
		case col-left+w > textWidth:
			return false
		default:
			if w == 1 && c.rulers[col-left] {
				st = rulerStyle(st)
			}
			if onCursorLine {
				st = cursorLineStyle(st)
			}
			r.add(text.VisibleControls(g), st, w)
		}
		col += w
		return true
	}
	// fill draws blanks up to the last ruler, at the end of a row.
	fill := func() {
		end := c.lastRuler
		if onCursorLine {
			end = textWidth // the highlight reaches the window's edge
		}
		for col-left < end && draw(" ", &stylePlain, 1) {
		}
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
	// Indent guides: every guideStep columns before guideUntil, in the
	// whitespace before guidePast, on a blank line its line break too.
	guideStep, guideUntil, guidePast, guideBlank := 0, 0, start, false
	if m.indentGuides {
		guideStep, guideUntil, guidePast, guideBlank = indentGuides(win.b.ed, line)
	}
	showWhitespace := m.whitespace == "all"
	isGuide := func(pos, col int) bool {
		in := pos < guidePast || guideBlank && pos == guidePast
		return guideStep > 0 && in && col < guideUntil && col%guideStep == 0
	}
	cell := func(p int, g string, w int, guide bool) bool {
		layer := layerPlain
		switch {
		case p == c.primary:
			layer = layerCursor
		case c.cursors[p]:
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
		if p == c.primary {
			curX, curY = gw+col-left, len(rows)
		}
		if l, ok := c.labels[p]; ok {
			return draw(l+strings.Repeat(" ", max(w-1, 0)), &styleJumpLabel, w)
		}
		if guide && layer == layerPlain {
			return draw(editor.IndentGuide+strings.Repeat(" ", max(w-1, 0)), &styleIndentGuide, w)
		}
		if showWhitespace && strings.TrimSpace(g) == "" {
			if mark := whitespaceMark(t, p); mark != "" {
				if layer == layerPlain {
					st = &styleWhitespace
				}
				return draw(mark+strings.Repeat(" ", max(w-1, 0)), st, w)
			}
		}
		return draw(g, st, w)
	}

	// Up to the row below the window, whose first glyph ends the drawing;
	// without soft wrap, up to the window's right edge.
	layout, virtStyles := m.lineLayoutStyled(win, line, c.wrap, c.until-1, -1, left+textWidth)
	lastLine := line == t.LenLines()-1
	rowNo := 0
	// continued starts a continued row: blank gutter, indent, indicator.
	continued := func() {
		r = row{}
		r.add(strings.Repeat(" ", gw), gs, gw)
		col = 0
		put(strings.Repeat(" ", layout.Indicators[rowNo-1]), &stylePlain)
		put(editor.WrapIndicator, &styleGutter)
	}
	glyphs := layout.Glyphs
	// The rows above the window are left empty without going through
	// their glyphs: a very long line has thousands.
	if c.from > 0 {
		if first := sort.Search(len(glyphs), func(i int) bool { return glyphs[i].Row >= c.from }); first < len(glyphs) {
			for range glyphs[first].Row {
				rows = append(rows, "")
			}
			rowNo, glyphs = glyphs[first].Row, glyphs[first:]
			continued()
		}
	}
	// Without wrap, the glyphs left of the window are skipped the same
	// way, up to the first hint: hints shift what follows them, and the
	// layout's columns leave them out.
	if c.wrap == 0 && left > 0 {
		k := sort.Search(len(glyphs), func(i int) bool { return glyphs[i].Col+glyphs[i].Width > left })
		if len(lineHints) > 0 {
			k = min(k, sort.Search(len(glyphs), func(i int) bool { return glyphs[i].Pos >= lineHints[0].at }))
		}
		if k > 0 && k < len(glyphs) {
			col, glyphs = glyphs[k].Col, glyphs[k:]
		}
	}
	for _, g := range glyphs {
		if g.Row != rowNo {
			if rowNo < c.from {
				rows = append(rows, "") // above the window
			} else {
				fill()
				rows = append(rows, r.String())
			}
			rowNo = g.Row
			if c.until > 0 && rowNo >= c.until {
				break // below the window
			}
			continued()
		}
		if rowNo < c.from {
			continue
		}
		if g.Virtual > 0 {
			put(g.Text, virtStyles[g.Virtual-1])
			continue
		}
		if g.Len == 0 { // the end of the text
			if lastLine && c.cursors[t.Len()] {
				cell(t.Len(), " ", 1, false) // a cursor past the last character
			}
			continue
		}
		if !cell(g.Pos, g.Text, g.Width, g.Row == 0 && isGuide(g.Pos, g.Col)) && c.wrap == 0 {
			break
		}
	}
	// A blank line's guides go on past its end.
	for guideStep > 0 && guideBlank && rowNo == 0 {
		next := (col + guideStep - 1) / guideStep * guideStep
		if next >= guideUntil || !put(strings.Repeat(" ", next-col), &stylePlain) || !draw(editor.IndentGuide, &styleIndentGuide, 1) {
			break
		}
	}
	for _, h := range lineHints { // at the end of the text
		if !put(h.label, hintStyle(h)) {
			break
		}
	}
	if last, ok := win.b.ed.FoldAfter(line); ok {
		n := last - line
		label := fmt.Sprintf("⋯ %d lines", n) // after the line end's cell
		if n == 1 {
			label = "⋯ 1 line"
		}
		put(label, &styleHint)
	}
	if c.wrap == 0 {
		if ls := win.b.lenses.on(start, max(end, start+1)); len(ls) > 0 && win.b.lenses.version == win.b.ed.Version() {
			put(lensLabel(ls), &styleHint)
		}
		if bl := m.blameLabel(win, line); bl != "" {
			put(bl, &styleHint)
		}
		if iv := m.inlineValueLabel(win, line); iv != "" {
			put(iv, &styleInlineValue)
		}
	}
	fill()
	rows = append(rows, r.String())
	return rows, curX, curY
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
	msg = text.VisibleControls(msg)
	st := severityStyle(best.Severity)
	return ansi.Truncate(st.Render(severitySigns[best.Severity]+" "+msg), m.width, "…")
}

func (m *Model) renderBottom() string {
	switch {
	case m.promptLine() != "":
		return m.promptLine()
	case m.isError:
		return styleError.Render(text.VisibleControls(m.message))
	case m.message == "":
		if d := m.diagnosticAtCursor(); d != "" {
			return d
		}
		if p := m.progressLine(); p != "" {
			return styleStatusInactive.Render(text.VisibleControls(p))
		}
		return ""
	default:
		return text.VisibleControls(m.message)
	}
}

// renderPopup lists the keys of an open submap with their help texts.
// It is at most maxHeight rows tall; keys that do not fit are cut, and a
// last row says so.
func renderPopup(sub *keys.Keymap, maxWidth, maxHeight int) string {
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
	inner := maxWidth - stylePopup.GetHorizontalFrameSize() // what the border and padding leave
	var b strings.Builder
	b.WriteString(stylePopupTitle.Render(text.Fit(sub.Name, max(inner, 1))))
	for _, e := range entries {
		b.WriteString("\n")
		b.WriteString(stylePopupKey.Render(fmt.Sprintf("%-*s", keyWidth, e.Key)))
		b.WriteString("  ")
		b.WriteString(text.Fit(helpOf(e.Binding), max(inner-keyWidth-2, 1)))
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
		label += ": "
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

// promptCursorX is the column of the prompt's cursor on the bottom line.
func (m *Model) promptCursorX() int {
	label, input, _ := m.b.ed.Prompt()
	if label != ":" {
		label += ": "
	}
	rs := []rune(input)
	return uniseg.StringWidth(label + string(rs[:min(m.b.ed.PromptCursor(), len(rs))]))
}

// promptCompletionRow lists the open prompt's completions on one row,
// scrolled so the chosen one shows; "" without any.
func (m *Model) promptCompletionRow() string {
	items, sel := m.b.ed.PromptCompletions()
	if len(items) == 0 {
		return ""
	}
	widths := make([]int, len(items))
	for i, it := range items {
		widths[i] = uniseg.StringWidth(it) + 2
	}
	first := 0 // scroll right until the chosen item fits
	for sum := func() int {
		n := 0
		for _, w := range widths[first : max(sel, 0)+1] {
			n += w
		}
		return n
	}; sel >= 0 && first < sel && sum() > m.width; {
		first++
	}
	var b strings.Builder
	used := 0
	for i := first; i < len(items) && used+widths[i] <= m.width; i++ {
		st := styleMenu
		if i == sel {
			st = styleMenuSelected
		}
		b.WriteString(st.Render(" " + items[i] + " "))
		used += widths[i]
	}
	if used < m.width {
		b.WriteString(styleMenu.Render(strings.Repeat(" ", m.width-used)))
	}
	return b.String()
}

// rulerStyle is st on a ruler column: with the ruler's background unless
// st has one, as a selection or cursor does.
func rulerStyle(st *lipgloss.Style) *lipgloss.Style {
	if _, none := st.GetBackground().(lipgloss.NoColor); !none && st.GetBackground() != nil {
		return st
	}
	r := st.Background(rulerColor)
	return &r
}

// cursorLineStyle is st on a line with a cursor: with the cursorline
// background unless st has one, as a selection or a ruler does.
func cursorLineStyle(st *lipgloss.Style) *lipgloss.Style {
	if _, none := st.GetBackground().(lipgloss.NoColor); !none && st.GetBackground() != nil {
		return st
	}
	r := st.Background(cursorLineColor)
	return &r
}

// shownLinesBetween counts the lines from a to b that folds do not hide,
// b's included: what a count before j or k moves over.
func shownLinesBetween(ed *editor.Editor, a, b int) int {
	lo, hi := min(a, b), max(a, b)
	n := hi - lo
	t := ed.Text()
	for _, f := range ed.Folds() {
		first, last := f.Lines(t)
		n -= max(0, min(last, hi)-max(first, lo+1)+1)
	}
	return n
}

// indentGuides are the indent guides of a line: a guide every step
// columns before until, in the leading whitespace, which ends at past. A
// blank line takes the smaller indent of the lines around it, so a block's
// guides go on through it; past is then the line's end.
func indentGuides(ed *editor.Editor, line int) (step, until, past int, blank bool) {
	step = len(ed.Indent())
	if ed.Indent() == "\t" {
		step = ed.TabWidth()
	}
	if step == 0 {
		return 0, 0, 0, false
	}
	t := ed.Text()
	until, past, blank = leadingIndent(ed, line)
	if blank {
		above, below := -1, -1
		for l, n := line-1, 0; l >= 0 && n < 100 && above < 0; l, n = l-1, n+1 {
			if w, _, b := leadingIndent(ed, l); !b {
				above = w
			}
		}
		for l, n := line+1, 0; l < t.LenLines() && n < 100 && below < 0; l, n = l+1, n+1 {
			if w, _, b := leadingIndent(ed, l); !b {
				below = w
			}
		}
		until = max(min(above, below), 0)
	}
	return step, until, past, blank
}

// leadingIndent is the width of a line's leading spaces and tabs, the byte
// after them, and whether nothing else is on the line.
func leadingIndent(ed *editor.Editor, line int) (width, past int, blank bool) {
	t := ed.Text()
	start, end := t.LineStart(line), t.LineEnd(line)
	s := t.Slice(start, end)
	i := 0
	for ; i < len(s) && (s[i] == ' ' || s[i] == '\t'); i++ {
		if s[i] == '\t' {
			width += ed.TabWidth() - width%ed.TabWidth()
		} else {
			width++
		}
	}
	return width, start + i, i == len(s)
}

// whitespaceMark is what the whitespace.render option shows for the
// whitespace at p, as Helix's defaults; "" for other characters.
func whitespaceMark(t text.Rope, p int) string {
	r, ok := runeAt(t, p)
	if !ok {
		return ""
	}
	switch r {
	case ' ':
		return "·"
	case '\t':
		return "→"
	case '\n', '\r':
		return "⏎"
	case '\u00a0':
		return "⍽"
	case '\u202f':
		return "␣"
	}
	return ""
}

// runeAt is the character at p.
func runeAt(t text.Rope, p int) (rune, bool) {
	if p >= t.Len() {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(t.Slice(p, min(p+utf8.UTFMax, t.Len())))
	return r, true
}
