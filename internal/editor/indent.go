package editor

import (
	"strings"

	"github.com/hang-editor/hang/internal/text"
)

// DefaultIndent is the indent unit when the text does not show one.
const DefaultIndent = "\t"

// maxIndent is the widest space indent detection considers.
const maxIndent = 16

// DetectIndent guesses the indent unit from how indentation grows between
// lines in the first thousand, as Helix does: "\t", some spaces, or "" when
// it is not sure.
func DetectIndent(t text.Rope) string {
	var hist [maxIndent + 1]int // 0 counts tabs, n counts n spaces
	prevTabs, prevCount := false, 0
	lines := min(t.LenLines(), 1000)
outer:
	for l := 0; l < lines; l++ {
		line := t.Slice(t.LineStart(l), t.LineStart(l+1))
		if line == "" {
			continue
		}
		var tabs bool
		switch line[0] {
		case '\t':
			tabs = true
		case ' ':
		case '\n', '\r':
			continue // blank
		default:
			prevTabs, prevCount = false, 0
			continue
		}
		count, done := 1, false
		for _, c := range line[1:] {
			switch {
			case c == '\t' && tabs && !done, c == ' ' && !tabs && !done:
				count++
			case isHelixWhitespace(c):
				done = true
			case c == '\n' || c == '\r':
				continue outer // only whitespace: blank
			default:
				goto counted
			}
			if count > 256 {
				continue outer
			}
		}
	counted:
		if (prevTabs == tabs || prevCount == 0) && prevCount < count {
			if tabs {
				hist[0]++
			} else if amount := count - prevCount; amount <= maxIndent {
				hist[amount]++
			}
		}
		prevTabs, prevCount = tabs, count
	}
	hist[0] *= 2 // tabs are a strong sign

	best := 0
	for i := range hist {
		if hist[i] >= hist[best] { // the last of equals, as Rust's max_by_key
			best = i
		}
	}
	second := 0
	for i, n := range hist {
		if i != best && n > second {
			second = n
		}
	}
	if hist[best] >= 1 && float64(second)/float64(hist[best]) < 0.66 {
		if best == 0 {
			return "\t"
		}
		return strings.Repeat(" ", best)
	}
	return ""
}

// isHelixWhitespace is Helix's char_is_whitespace, without line breaks.
func isHelixWhitespace(c rune) bool {
	switch c {
	case '\t', ' ', '\u00a0', '\u180e', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return c >= '\u2000' && c <= '\u200b'
}

// Indent returns the indent unit, such as "\t" or four spaces.
func (e *Editor) Indent() string { return e.indent }

// SetLineEnding sets the line break new lines get: "\n" or "\r\n"; ""
// detects it from the text.
func (e *Editor) SetLineEnding(nl string) {
	if nl == "" {
		nl = DetectLineEnding(e.text)
	}
	e.lineEnding = nl
}

// LineEnding is the line break new lines get.
func (e *Editor) LineEnding() string {
	if e.lineEnding == "" {
		return "\n"
	}
	return e.lineEnding
}

// WithLineEnding gives the line breaks of s, text from elsewhere about to
// be inserted, the buffer's line break, so a file with CRLF line breaks
// does not get mixed ones.
func (e *Editor) WithLineEnding(s string) string {
	if e.LineEnding() != "\r\n" || !strings.Contains(s, "\n") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// DetectLineEnding is the text's first line break, "\n" without one.
func DetectLineEnding(t text.Rope) string {
	if t.LenLines() > 1 {
		if end := t.LineStart(1); end >= 2 && t.Slice(end-2, end) == "\r\n" {
			return "\r\n"
		}
	}
	return "\n"
}

// SetTabWidth sets how many columns apart tab stops are; n < 1 restores
// the default.
func (e *Editor) SetTabWidth(n int) { e.tabWidth = n }

// TabWidth is how many columns apart tab stops are.
func (e *Editor) TabWidth() int {
	if e.tabWidth < 1 {
		return DefaultTabWidth
	}
	return e.tabWidth
}

// SetIndent sets the indent unit; "" keeps the current one.
func (e *Editor) SetIndent(unit string) {
	if unit != "" {
		e.indent = unit
	}
}

// indentWidth is the visual width of one indent unit.
func (e *Editor) indentWidth() int {
	if e.indent == "\t" {
		return e.TabWidth()
	}
	return len(e.indent)
}

// indentLevel is how many indent units a line's leading whitespace is
// wide, rounded down.
func (e *Editor) indentLevel(line string) int {
	w := 0
	for _, c := range line {
		switch c {
		case ' ':
			w++
		case '\t':
			w += e.TabWidth()
		default:
			return w / e.indentWidth()
		}
	}
	return w / e.indentWidth()
}

// selectedLines returns each line the selections touch, once, in order.
func (e *Editor) selectedLines() []int {
	var lines []int
	last := -1
	for _, r := range e.sel.Ranges {
		from, to := r.LineRange(e.text)
		for l := max(from, last+1); l <= to; l++ {
			lines = append(lines, l)
		}
		last = max(last, to)
	}
	return lines
}

var (
	IndentLines = &Action{Name: "indent", Help: "Indent selection", Run: func(e *Editor, c Ctx) {
		t := e.text
		unit := strings.Repeat(e.indent, c.Count)
		var edits []text.Edit
		for _, l := range e.selectedLines() {
			if strings.TrimSpace(t.Slice(t.LineStart(l), t.LineStart(l+1))) == "" {
				continue
			}
			at := t.LineStart(l)
			edits = append(edits, text.Edit{From: at, To: at, Text: unit})
		}
		e.Apply(text.NewChangeSet(t.Len(), edits), nil)
		e.exitSelectMode()
	}}
	UnindentLines = &Action{Name: "unindent", Help: "Unindent selection", Run: func(e *Editor, c Ctx) {
		t := e.text
		want := c.Count * e.indentWidth()
		var edits []text.Edit
		for _, l := range e.selectedLines() {
			start := t.LineStart(l)
			line := t.Slice(start, t.LineStart(l+1))
			w, n := 0, 0
			for _, ch := range line {
				if ch == ' ' {
					w++
				} else if ch == '\t' {
					w = (w/e.TabWidth() + 1) * e.TabWidth()
				} else {
					break
				}
				n++
				if w >= want {
					break
				}
			}
			if n > 0 {
				edits = append(edits, text.Edit{From: start, To: start + n})
			}
		}
		e.Apply(text.NewChangeSet(t.Len(), edits), nil)
		e.exitSelectMode()
	}}
)

// smartTab inserts an indent unit when every cursor has only whitespace
// before it on its line. Otherwise Helix moves to the end of the syntax
// node, which needs a syntax tree hang does not have yet, so it does
// nothing.
func (e *Editor) smartTab() {
	t := e.text
	for _, r := range e.sel.Ranges {
		pos := r.Cursor(t)
		if strings.TrimLeft(t.Slice(t.LineStart(t.ByteToLine(pos)), pos), " \t") != "" {
			return
		}
	}
	e.InsertText(e.indent)
}

// deleteBackward deletes before each cursor: a whole indent unit of spaces
// within the indentation, otherwise count graphemes.
func (e *Editor) deleteBackward(c Ctx) {
	t := e.text
	edits := make([]text.Edit, 0, len(e.sel.Ranges))
	for _, r := range e.sel.Ranges {
		pos := r.Cursor(t)
		fragment := t.Slice(t.LineStart(t.ByteToLine(pos)), pos)
		if fragment == "" || strings.Trim(fragment, " \t") != "" || fragment[len(fragment)-1] == '\t' {
			from := text.NthPrevGraphemeBoundary(t, pos, c.Count)
			if strings.Trim(fragment, " \t") != "" && e.deletesPair(r, pos) {
				// an empty pair goes as a whole, as in Helix
				edits = append(edits, text.Edit{From: from, To: text.NthNextGraphemeBoundary(t, pos, c.Count)})
				continue
			}
			if fragment != "" && fragment[len(fragment)-1] == '\t' && strings.Trim(fragment, " \t") == "" {
				from = pos - 1
			}
			edits = append(edits, text.Edit{From: from, To: pos})
			continue
		}
		width := 0
		for _, ch := range fragment {
			if ch == '\t' {
				width += e.TabWidth()
			} else {
				width++
			}
		}
		drop := width % e.indentWidth()
		if drop == 0 {
			drop = e.indentWidth()
		}
		start := pos
		for i := len(fragment) - 1; i >= 0 && pos-start < drop && fragment[i] == ' '; i-- {
			start--
		}
		edits = append(edits, text.Edit{From: start, To: pos})
	}
	e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), nil)
}

// insertNewline breaks each line at the cursor, as Helix does without a
// syntax tree: whitespace before the cursor is dropped, and the new line is
// indented to the old one's level in whole units. On a line that is blank
// up to the cursor, the break goes in front of it instead.
func (e *Editor) insertNewline() {
	t := e.text
	edits := make([]text.Edit, 0, len(e.sel.Ranges))
	lastPos := 0
	for _, r := range e.sel.Ranges {
		pos := r.Cursor(t)
		line := t.ByteToLine(pos)
		start := t.LineStart(line)
		before := t.Slice(start, pos)
		trimmed := strings.TrimRightFunc(before, isSpaceRune)
		if trimmed == "" {
			edits = append(edits, text.Edit{From: start, To: start, Text: e.LineEnding()})
			continue
		}
		from := max(lastPos, min(start+len(trimmed), pos))
		lastPos = pos
		indent := strings.Repeat(e.indent, e.indentLevel(t.Slice(start, t.LineStart(line+1))))
		edits = append(edits, text.Edit{From: from, To: pos, Text: e.LineEnding() + indent})
	}
	e.Apply(text.NewChangeSet(t.Len(), edits), nil)
}

func isSpaceRune(r rune) bool { return isHelixWhitespace(r) }
