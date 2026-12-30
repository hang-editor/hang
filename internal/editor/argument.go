package editor

import (
	"unicode"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// argumentObject selects the argument around the cursor in the innermost
// brackets around it: an entry between their commas, such as an
// argument of a call, a parameter or an item of a list. Inside is the
// entry without the space around it; around takes its comma and the
// space after that too, or the comma before it for the last entry.
// Commas in nested brackets and in strings do not count. Helix needs a
// syntax tree for this; hang reads the brackets.
func argumentObject(t text.Rope, r text.Range, around bool) text.Range {
	pos := r.Cursor(t)
	open, ok := enclosingOpen(t, pos)
	if !ok {
		return r
	}
	// The entries: their starts, and the commas or the closing bracket
	// that end them.
	starts, ends := []int{open + 1}, []int(nil)
	depth, quote := 0, rune(0)
	closed := false
	for i := open + 1; i < t.Len() && !closed; {
		c, size := t.RuneAt(i)
		switch {
		case quote != 0:
			if c == '\\' {
				i += size
				if i < t.Len() {
					_, size = t.RuneAt(i)
				}
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			if depth == 0 {
				ends, closed = append(ends, i), true
			}
			depth--
		case c == ',' && depth == 0:
			ends = append(ends, i)
			starts = append(starts, i+1)
		}
		i += size
	}
	if !closed {
		return r
	}
	k := len(ends) - 1
	for j := range ends {
		if pos <= ends[j] {
			k = j
			break
		}
	}
	from, to := trimSpace(t, starts[k], ends[k])
	if from >= to {
		return r // nothing there, as in ()
	}
	if around {
		switch {
		case k < len(ends)-1: // its comma, and the space up to the next
			next, _ := trimSpace(t, starts[k+1], ends[k+1])
			to = next
		case k > 0: // the last: the comma before it
			from = ends[k-1]
		}
	}
	if r.Forward() {
		return text.Range{Anchor: from, Head: to}
	}
	return text.Range{Anchor: to, Head: from}
}

// enclosingOpen is the opening bracket of the innermost brackets around
// pos.
func enclosingOpen(t text.Rope, pos int) (int, bool) {
	depth := 0
	for i := pos; i > 0; {
		c, size := t.RuneBefore(i)
		i -= size
		switch c {
		case ')', ']', '}':
			if i != pos { // a bracket under the cursor closes nothing yet
				depth++
			}
		case '(', '[', '{':
			if depth == 0 {
				return i, true
			}
			depth--
		}
	}
	return 0, false
}

// trimSpace narrows [from, to) to leave out the space at both ends.
func trimSpace(t text.Rope, from, to int) (int, int) {
	for from < to {
		c, size := t.RuneAt(from)
		if !unicode.IsSpace(c) {
			break
		}
		from += size
	}
	for to > from {
		c, size := t.RuneBefore(to)
		if !unicode.IsSpace(c) {
			break
		}
		to -= size
	}
	return from, to
}
