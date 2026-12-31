package editor

import (
	"unicode"
	"unicode/utf8"

	"github.com/hang-editor/hang/internal/text"
)

// The plain text versions of Helix's match mode: bracket matching, word,
// paragraph and pair text objects. Positions are byte offsets; Helix
// counts chars, so steps go rune by rune.

// bracketPairs are the pairs Helix matches and surrounds with. Other
// characters pair with themselves.
var bracketPairs = [][2]rune{{'(', ')'}, {'{', '}'}, {'[', ']'}, {'<', '>'}, {'‘', '’'}, {'“', '”'}, {'«', '»'}, {'「', '」'}, {'（', '）'}}

func isOpenBracket(c rune) bool {
	for _, p := range bracketPairs {
		if p[0] == c {
			return true
		}
	}
	return false
}

func isCloseBracket(c rune) bool {
	for _, p := range bracketPairs {
		if p[1] == c {
			return true
		}
	}
	return false
}

// closestPair is Helix's find_nth_closest_pairs_plain: the count-th
// bracket pair that encloses r, found by walking forward to a closing
// bracket whose opening one lies before r. It returns the opening and
// closing positions.
func closestPair(t text.Rope, r text.Range, skip int) (int, int, bool) {
	var stack []rune
	pos := r.From()
	limit := r.To()
	if limit > 0 {
		_, size := t.RuneBefore(limit)
		limit -= size
	}
	after := pos // one char past pos
	if pos < t.Len() {
		_, size := t.RuneAt(pos)
		after = pos + size
	}
	for p := pos; p < t.Len(); {
		ch, size := t.RuneAt(p)
		closePos := p
		p += size
		if isOpenBracket(ch) {
			stack = append(stack, ch)
			continue
		}
		if !isCloseBracket(ch) {
			continue
		}
		open, close := pairOf(ch)
		if len(stack) > 0 && stack[len(stack)-1] == open {
			stack = stack[:len(stack)-1]
			continue
		}
		openPos, ok := findNthOpen(t, open, close, closePos, 1)
		if ok && openPos <= after && closePos >= limit {
			if skip > 1 {
				skip--
				continue
			}
			return openPos, closePos, true
		}
	}
	return 0, 0, false
}

// pairOf returns the open and close character for ch.
func pairOf(ch rune) (rune, rune) {
	for _, p := range bracketPairs {
		if ch == p[0] || ch == p[1] {
			return p[0], p[1]
		}
	}
	return ch, ch
}

// maxPlainScan limits how far bracket matching looks, as Helix's
// MAX_PLAINTEXT_SCAN.
const maxPlainScan = 10000

// matchBracket finds the bracket matching the one at pos, as Helix's
// find_matching_bracket_plaintext. Quotes are not matched.
func matchBracket(t text.Rope, pos int) (int, bool) {
	if pos >= t.Len() {
		return 0, false
	}
	ch, size := t.RuneAt(pos)
	open, close := pairOf(ch)
	if open == close {
		return 0, false
	}
	other, forward := close, ch == open
	if !forward {
		other = open
	}
	depth := 1
	p := pos
	if forward {
		p += size
	}
	for i := 0; i < maxPlainScan; i++ {
		var c rune
		if forward {
			if p >= t.Len() {
				return 0, false
			}
			var n int
			c, n = t.RuneAt(p)
			if c == other && depth == 1 {
				return p, true
			}
			p += n
		} else {
			if p <= 0 {
				return 0, false
			}
			var n int
			c, n = t.RuneBefore(p)
			p -= n
			if c == other && depth == 1 {
				return p, true
			}
		}
		switch c {
		case ch:
			depth++
		case other:
			depth--
		}
	}
	return 0, false
}

// isBlank is Helix's char_is_whitespace: whitespace other than line
// breaks.
func isBlank(c rune) bool { return c != '\n' && c != '\r' && unicode.IsSpace(c) }

func category(c rune) text.CharCategory {
	if c == '\r' {
		return text.Eol
	}
	return text.Categorize(c)
}

// wordBoundary is Helix's find_word_boundary.
func wordBoundary(t text.Rope, pos int, forward, long bool) int {
	var prev text.CharCategory
	switch {
	case forward && pos == 0, !forward && pos == t.Len():
		prev = text.Whitespace
	case forward:
		c, _ := t.RuneBefore(pos)
		prev = category(c)
	default:
		c, _ := t.RuneAt(pos)
		prev = category(c)
	}
	for {
		var c rune
		var n int
		if forward {
			if pos >= t.Len() {
				return pos
			}
			c, n = t.RuneAt(pos)
		} else {
			if pos <= 0 {
				return pos
			}
			c, n = t.RuneBefore(pos)
		}
		cat := category(c)
		if cat == text.Eol || cat == text.Whitespace {
			return pos
		}
		if !long && cat != prev && pos != 0 && pos != t.Len() {
			return pos
		}
		if forward {
			pos += n
		} else {
			pos -= n
		}
		prev = cat
	}
}

// wordObject is Helix's textobject_word.
func wordObject(t text.Rope, r text.Range, around, long bool) text.Range {
	pos := r.Cursor(t)
	start := wordBoundary(t, pos, false, long)
	end := pos
	if pos < t.Len() {
		c, n := t.RuneAt(pos)
		if cat := category(c); cat != text.Whitespace && cat != text.Eol {
			end = wordBoundary(t, pos+n, true, long)
		}
	}
	if start == end || !around {
		return text.Range{Anchor: start, Head: end}
	}
	right := end
	for right < t.Len() {
		c, n := t.RuneAt(right)
		if !isBlank(c) {
			break
		}
		right += n
	}
	if right > end {
		return text.Range{Anchor: start, Head: right}
	}
	left := start
	for left > 0 {
		c, n := t.RuneBefore(left)
		if !isBlank(c) {
			break
		}
		left -= n
	}
	return text.Range{Anchor: left, Head: end}
}

// lineIsBreak is Helix's rope_is_line_ending for a line: true when the
// line holds nothing but its line break.
func lineIsBreak(t text.Rope, line int) bool {
	s := t.Slice(t.LineStart(line), t.LineStart(line+1))
	return s == "\n" || s == "\r\n"
}

// paragraphObject is Helix's textobject_paragraph.
func paragraphObject(t text.Rope, r text.Range, around bool, count int) text.Range {
	lines := t.LenLines()
	line := r.CursorLine(t)
	prevEmpty := lineIsBreak(t, max(line-1, 0))
	currEmpty := lineIsBreak(t, line)
	// Helix checks the previous line here too (line.saturating_sub(1) in
	// 25.07); hang does the same to select what Helix selects.
	nextEmpty := prevEmpty
	lastChar := text.PrevGraphemeBoundary(t, t.LineStart(line+1)) == r.Cursor(t)
	prevEmptyToLine := prevEmpty && !currEmpty
	currEmptyToLine := currEmpty && !nextEmpty

	// back walks lines backwards from below b: over break lines, then over
	// text lines, returning the first line of the paragraph.
	back := func(b int) int {
		for b > 0 && lineIsBreak(t, b-1) {
			b--
		}
		for b > 0 && !lineIsBreak(t, b-1) {
			b--
		}
		return b
	}
	lineBack := line
	if prevEmptyToLine || currEmptyToLine {
		lineBack++
	}
	if !(currEmptyToLine && lastChar) {
		lineBack = back(lineBack)
	}
	if currEmptyToLine && lastChar {
		line++
	}
	done := 0
	for i := 0; i < count; i++ {
		moved := false
		for line < lines && !lineIsBreak(t, line) {
			line++
			moved = true
		}
		for line < lines && lineIsBreak(t, line) {
			line++
		}
		if moved {
			done++
		}
	}
	if done != count && line >= lines {
		lineBack = back(lineBack)
	}
	if !around {
		for line > 0 && lineIsBreak(t, line-1) {
			line--
		}
	}
	return text.Range{Anchor: t.LineStart(lineBack), Head: t.LineStart(line)}
}

// findNthOpen is Helix's find_nth_open_pair.
func findNthOpen(t runes, open, close rune, pos, n int) (int, bool) {
	if pos >= t.Len() {
		return 0, false
	}
	if s, ok := t.(textString); ok && asciiPair(open, close) {
		return findNthOpenString(string(s), byte(open), byte(close), pos, n)
	}
	c, _ := t.RuneAt(pos)
	if c == open {
		return pos, true
	}
	for i := 0; i < n; i++ {
		skip := 0
		for {
			if pos <= 0 {
				return 0, false
			}
			c, size := t.RuneBefore(pos)
			pos -= size
			if c == close {
				skip++
			} else if c == open {
				if skip == 0 {
					break
				}
				skip--
			}
		}
	}
	return pos, true
}

// findNthClose is Helix's find_nth_close_pair.
func findNthClose(t runes, open, close rune, pos, n int) (int, bool) {
	if pos >= t.Len() {
		return 0, false
	}
	c, size := t.RuneAt(pos)
	if s, ok := t.(textString); ok && asciiPair(open, close) {
		return findNthCloseString(string(s), byte(open), byte(close), pos, size, n)
	}
	if c == close {
		return pos, true
	}
	pos += size
	for i := 0; i < n; i++ {
		skip := 0
		for {
			if pos >= t.Len() {
				return 0, false
			}
			c, size := t.RuneAt(pos)
			if c == open {
				skip++
			} else if c == close {
				if skip == 0 {
					break
				}
				skip--
			}
			pos += size
		}
		if i < n-1 {
			_, size := t.RuneAt(pos)
			pos += size
		}
	}
	return pos, true
}

// runes is text read a character at a time: a text.Rope, or a string
// (textString) where a scan reads much of a large text.
type runes interface {
	Len() int
	RuneAt(pos int) (rune, int)
	RuneBefore(pos int) (rune, int)
}

// textString is a text as a string, read as a text.Rope is: walking the
// rope's tree for every character costs a scan of a large file 50 ms.
type textString string

func (s textString) Len() int { return len(s) }

func (s textString) RuneAt(pos int) (rune, int) {
	if pos < 0 || pos >= len(s) {
		return utf8.RuneError, 0
	}
	return utf8.DecodeRuneInString(string(s[pos:]))
}

func (s textString) RuneBefore(pos int) (rune, int) {
	if pos <= 0 || pos > len(s) {
		return utf8.RuneError, 0
	}
	return utf8.DecodeLastRuneInString(string(s[:pos]))
}

// pairPositions is Helix's find_nth_pairs_pos: where the nth pair of ch
// around the cursor opens and closes.
func pairPositions(t text.Rope, ch rune, r text.Range, n int) (int, int, bool) {
	return pairPositionsIn(t, t, ch, r, n)
}

// pairPositionsIn is pairPositions reading the characters from src, the
// text of t.
func pairPositionsIn(t text.Rope, src runes, ch rune, r text.Range, n int) (int, int, bool) {
	if t.LenChars() < 2 || r.To() >= t.Len() {
		return 0, 0, false
	}
	open, close := pairOf(ch)
	pos := r.Cursor(t)
	var from, to int
	var ok1, ok2 bool
	if open == close {
		if c, _ := src.RuneAt(pos); c == open {
			return 0, 0, false // which side would be ambiguous
		}
		from, ok1 = findNthPrevRune(src, open, pos, n)
		to, ok2 = findNthNextRune(src, close, pos, n)
	} else {
		from, ok1 = findNthOpen(src, open, close, pos, n)
		to, ok2 = findNthClose(src, open, close, pos, n)
	}
	return from, to, ok1 && ok2
}

// findNthNextRune is Helix's search::find_nth_next: the nth ch at or
// after pos.
func findNthNextRune(t runes, ch rune, pos, n int) (int, bool) {
	if pos >= t.Len() || n == 0 {
		return 0, false
	}
	if s, ok := t.(textString); ok && ch < 0x80 {
		return findNthNextByte(string(s), byte(ch), pos, n)
	}
	for i := 0; i < n; i++ {
		for {
			if pos >= t.Len() {
				return 0, false
			}
			c, size := t.RuneAt(pos)
			pos += size
			if c == ch {
				break
			}
		}
	}
	_, size := t.RuneBefore(pos)
	return pos - size, true
}

// findNthPrevRune is Helix's search::find_nth_prev: the nth ch before pos.
func findNthPrevRune(t runes, ch rune, pos, n int) (int, bool) {
	if pos == 0 || n == 0 {
		return 0, false
	}
	if s, ok := t.(textString); ok && ch < 0x80 {
		return findNthPrevByte(string(s), byte(ch), pos, n)
	}
	for i := 0; i < n; i++ {
		for {
			if pos <= 0 {
				return 0, false
			}
			c, size := t.RuneBefore(pos)
			pos -= size
			if c == ch {
				break
			}
		}
	}
	return pos, true
}

// pairObject is Helix's textobject_pair_surround.
// The character m stands for the closest pair of brackets.
func pairObject(t text.Rope, r text.Range, around bool, ch rune, count int) text.Range {
	var from, to int
	var ok bool
	if ch == 'm' {
		from, to, ok = closestPair(t, r, count)
	} else {
		from, to, ok = pairPositions(t, ch, r, count)
	}
	if !ok {
		return r
	}
	// The selection keeps its direction.
	switch {
	case around && r.Forward():
		return text.Range{Anchor: from, Head: text.NextGraphemeBoundary(t, to)}
	case around:
		return text.Range{Anchor: text.NextGraphemeBoundary(t, to), Head: from}
	case r.Forward():
		return text.Range{Anchor: text.NextGraphemeBoundary(t, from), Head: to}
	}
	return text.Range{Anchor: to, Head: text.NextGraphemeBoundary(t, from)}
}

func isASCIIAlnum(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// textObject returns the action of Helix's select-textobject-inner or
// select-textobject-around.
func textObject(name, help string, around bool) *Action {
	return &Action{Name: name, Help: help, Arg: true, Repeatable: true, Run: func(e *Editor, c Ctx) {
		ch := []rune(c.Arg)[0]
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			switch {
			case ch == 'w', ch == 'W':
				return wordObject(t, r, around, ch == 'W')
			case ch == 'p':
				return paragraphObject(t, r, around, c.Count)
			case ch == 'f':
				return e.symbolObject(r, "function", around)
			case ch == 't':
				return e.symbolObject(r, "type", around)
			case ch == 'T':
				return e.symbolObject(r, "test", around)
			case ch == 'a':
				return argumentObject(t, r, around)
			case ch == 'c':
				return e.commentObject(r, around)
			case ch == 'm' || !isASCIIAlnum(ch):
				return pairObject(t, r, around, ch, c.Count)
			}
			return r
		}))
	}}
}

var (
	SelectTextobjectInner  = textObject("select-textobject-inner", "Select inside object", false)
	SelectTextobjectAround = textObject("select-textobject-around", "Select around object", true)
	MatchBrackets          = &Action{Name: "match-brackets", Help: "Goto matching bracket", Run: func(e *Editor, c Ctx) {
		t := e.text
		extend := e.Mode().Name == "select"
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			if p, ok := matchBracket(t, r.Cursor(t)); ok {
				return r.PutCursor(t, p, extend)
			}
			return r
		}))
	}}
)
