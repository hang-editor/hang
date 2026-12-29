package editor

import (
	"math/big"
	"strings"
	"unicode"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// More Helix commands: columns, the last change, paragraphs and numbers.
var (
	GotoColumn = &Motion{Name: "goto_column", Help: "Goto column", Move: func(in MotionInput) (text.Range, bool) {
		t := in.Text
		line := in.Range.CursorLine(t)
		pos := min(text.NthNextGraphemeBoundary(t, t.LineStart(line), in.Ctx.Count-1), t.LineEnd(line))
		return in.Range.PutCursor(t, pos, in.Extend), true
	}}
	GotoLastModification = &Action{Name: "goto_last_modification", Help: "Goto last modification", Run: func(e *Editor, c Ctx) {
		pos, ok := e.history.LastEditPos()
		if !ok {
			return
		}
		extend := e.Mode().Name == "select"
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range { return r.PutCursor(e.text, pos, extend) }))
	}}
	GotoNextParagraph = &Action{Name: "goto_next_paragraph", Help: "Goto next paragraph", Repeatable: true, Run: func(e *Editor, c Ctx) {
		e.paragraph(c, true)
	}}
	GotoPrevParagraph = &Action{Name: "goto_prev_paragraph", Help: "Goto previous paragraph", Repeatable: true, Run: func(e *Editor, c Ctx) {
		e.paragraph(c, false)
	}}
	Increment = &Action{Name: "increment", Help: "Increment item under cursor", Run: func(e *Editor, c Ctx) { e.increment(c, 1) }}
	Decrement = &Action{Name: "decrement", Help: "Decrement item under cursor", Run: func(e *Editor, c Ctx) { e.increment(c, -1) }}
)

// paragraph moves every selection to the next or previous paragraph, as
// Helix's move_next_paragraph and move_prev_paragraph.
func (e *Editor) paragraph(c Ctx, forward bool) {
	t := e.text
	extend := e.Mode().Name == "select"
	// rope_is_line_ending: the line holds only its line break. The empty
	// last line (after a final break) does not count.
	empty := func(line int) bool {
		if line < 0 || line >= t.LenLines() {
			return false
		}
		return t.LineStart(line) == t.LineEnd(line) && t.LineEnd(line) < lineStartOrEnd(t, line+1)
	}
	e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
		cur := r.Cursor(t)
		line := t.ByteToLine(cur)
		last := t.LenLines() // lines_at iterates the lines from there to the end
		if forward {
			lastChar := text.PrevGraphemeBoundary(t, lineStartOrEnd(t, line+1)) == cur
			currEmpty := empty(line)
			nextEmpty := empty(min(line+1, last-1))
			currEmptyToLine := currEmpty && !nextEmpty
			if currEmptyToLine && lastChar {
				line++
			}
			prevLine := line
			for i := 0; i < c.Count; i++ {
				for line < last && !empty(line) {
					line++
				}
				for line < last && empty(line) {
					line++
				}
				if line == prevLine {
					break
				}
				prevLine = line
			}
			head := lineStartOrEnd(t, line)
			var anchor int
			switch {
			case extend:
				anchor = r.PutCursor(t, head, true).Anchor
			case currEmptyToLine && lastChar:
				anchor = r.Head
			default:
				anchor = cur
			}
			return text.Range{Anchor: anchor, Head: head}
		}
		firstChar := t.LineStart(line) == cur
		prevEmpty := empty(max(line-1, 0))
		currEmpty := empty(line)
		prevEmptyToLine := prevEmpty && !currEmpty
		if prevEmptyToLine && !firstChar {
			line++
		}
		// lines_at(line) reversed yields the lines before line, nearest first.
		prevLine := line
		for i := 0; i < c.Count; i++ {
			for line > 0 && empty(line-1) {
				line--
			}
			for line > 0 && !empty(line-1) {
				line--
			}
			if line == prevLine {
				break
			}
			prevLine = line
		}
		head := lineStartOrEnd(t, line)
		var anchor int
		switch {
		case extend:
			anchor = r.PutCursor(t, head, true).Anchor
		case prevEmptyToLine && firstChar:
			anchor = cur
		default:
			anchor = r.Head
		}
		return text.Range{Anchor: anchor, Head: head}
	}))
}

// lineStartOrEnd is Helix's line_to_char, which gives the end of the text
// for the line after the last.
func lineStartOrEnd(t text.Rope, line int) int {
	if line >= t.LenLines() {
		return t.Len()
	}
	return t.LineStart(line)
}

// increment adds count (times sign) to the integer each selection holds
// exactly, as Helix's increment: with the # register each further
// selection adds one more. Dates are not incremented yet.
func (e *Editor) increment(c Ctx, sign int64) {
	t := e.text
	amount := sign * int64(c.Count)
	var by int64
	if c.Register == "#" {
		by = sign
	}
	var edits []text.Edit
	ranges := make([]text.Range, 0, len(e.sel.Ranges))
	diff := 0
	for _, r := range e.sel.Ranges {
		frag := r.Fragment(t)
		from := r.From() + diff
		n, ok := incrementInteger(frag, amount)
		if !ok {
			n, ok = incrementDateTime(frag, amount)
		}
		amount += by
		if !ok {
			ranges = append(ranges, text.Range{Anchor: from, Head: r.To() + diff})
			continue
		}
		ranges = append(ranges, text.Range{Anchor: from, Head: from + len(n)})
		diff += len(n) - len(frag)
		edits = append(edits, text.Edit{From: r.From(), To: r.To(), Text: n})
	}
	if len(edits) == 0 {
		return
	}
	sel := text.Selection{Ranges: ranges, Primary: e.sel.Primary}.Normalize()
	e.Apply(text.NewChangeSet(t.Len(), edits), &sel)
	e.exitSelectMode()
}

// incrementInteger is Helix's increment::integer: decimal (which may go
// negative), 0x, 0o and 0b integers, with _ separators kept in place and
// zero padding kept.
func incrementInteger(s string, amount int64) (string, bool) {
	const sep = "_"
	if s == "" || strings.HasPrefix(s, sep) || strings.HasSuffix(s, sep) {
		return "", false
	}
	radix := 10
	switch {
	case strings.HasPrefix(s, "0x"):
		radix = 16
	case strings.HasPrefix(s, "0o"):
		radix = 8
	case strings.HasPrefix(s, "0b"):
		radix = 2
	}
	rs := []rune(s)
	var seps []int // separator indexes from the right
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i] == '_' {
			seps = append(seps, len(rs)-1-i)
		}
	}
	word := strings.ReplaceAll(s, sep, "")
	var out string
	if radix == 10 {
		v, ok := parseRustInt(word, 10)
		if !ok {
			return "", false
		}
		nv := new(big.Int).Add(v, big.NewInt(amount))
		width := len(word)
		switch {
		case v.Sign() < 0 && nv.Sign() >= 0:
			width--
		case v.Sign() >= 0 && nv.Sign() < 0:
			width++
		}
		width -= len(seps)
		if strings.HasPrefix(word, "0") || strings.HasPrefix(word, "-0") {
			out = padSigned(nv.String(), width)
		} else {
			out = nv.String()
		}
	} else {
		digits := word[2:]
		v, ok := parseRustInt(digits, radix)
		if !ok || v.Sign() < 0 || strings.HasPrefix(digits, "+") || strings.HasPrefix(digits, "-") {
			return "", false
		}
		nv := new(big.Int).Add(v, big.NewInt(amount))
		if nv.Sign() < 0 {
			nv.SetInt64(0)
		}
		width := len(s) - 2 - len(seps)
		body := nv.Text(radix)
		if radix == 16 {
			lower, upper := 0, 0
			for _, c := range digits {
				if unicode.IsLower(c) && c < 128 {
					lower++
				} else if unicode.IsUpper(c) && c < 128 {
					upper++
				}
			}
			if upper > lower {
				body = strings.ToUpper(body)
			}
		}
		if len(body) < width {
			body = strings.Repeat("0", width-len(body)) + body
		}
		out = s[:2] + body
	}
	// Put the separators back, from the right.
	b := []rune(out)
	for _, i := range seps {
		if i < len(b) {
			if at := len(b) - i; at > 0 {
				b = append(b[:at], append([]rune{'_'}, b[at:]...)...)
			}
		}
	}
	out = string(b)
	// More digits get more separators at the same spacing.
	if len(out) > len(s) && len(seps) > 0 {
		spacing := seps[0]
		if n := len(seps); n >= 2 {
			spacing = seps[n-1] - seps[n-2] - 1
		}
		prefix := 0
		if radix != 10 {
			prefix = 2
		}
		if idx := strings.Index(out, sep); idx >= 0 && spacing > 0 {
			for idx-prefix > spacing {
				idx -= spacing
				out = out[:idx] + sep + out[idx:]
			}
		}
	}
	return out, true
}

// parseRustInt parses like Rust's from_str_radix: an optional sign, then
// digits only.
func parseRustInt(s string, radix int) (*big.Int, bool) {
	body := strings.TrimPrefix(strings.TrimPrefix(s, "+"), "-")
	if body == "" {
		return nil, false
	}
	for _, c := range body {
		if !strings.ContainsRune("0123456789abcdefABCDEF"[:digitsOf(radix)], c) {
			return nil, false
		}
	}
	v, ok := new(big.Int).SetString(s, radix)
	return v, ok
}

func digitsOf(radix int) int {
	if radix == 16 {
		return 22
	}
	return radix
}

// padSigned zero-pads a decimal to width, after its sign, as Rust's
// {:0width$}.
func padSigned(n string, width int) string {
	neg := strings.HasPrefix(n, "-")
	digits := strings.TrimPrefix(n, "-")
	sign := 0
	if neg {
		sign = 1
	}
	if len(digits)+sign < width {
		digits = strings.Repeat("0", width-len(digits)-sign) + digits
	}
	if neg {
		return "-" + digits
	}
	return digits
}
