package text

import (
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// graphemeWindow is how far around a position grapheme boundaries are
// searched. Clusters longer than this are cut, which only affects
// pathological text such as long runs of combining marks.
const graphemeWindow = 64

// NextGraphemeBoundary returns the end of the grapheme cluster starting at
// pos, or the end of the text.
func NextGraphemeBoundary(r Rope, pos int) int {
	if pos >= r.Len() {
		return r.Len()
	}
	if midRune(r, pos) {
		pos = PrevGraphemeBoundary(r, pos) // the cluster pos is inside
	}
	if pos+1 == r.Len() || asciiPair(r.Slice(pos, pos+2)) {
		if c := r.Slice(pos, pos+1); c[0] < utf8.RuneSelf {
			return pos + 1
		}
	}
	window := r.Slice(pos, pos+graphemeWindow)
	cluster, _, _, _ := uniseg.FirstGraphemeClusterInString(window, -1)
	return pos + len(cluster)
}

// asciiPair reports whether two bytes are two ASCII characters with a
// grapheme boundary between them, as all but CR LF have: the common case
// the boundary functions answer without asking uniseg.
func asciiPair(b string) bool {
	return len(b) == 2 && b[0] < utf8.RuneSelf && b[1] < utf8.RuneSelf && (b[0] != '\r' || b[1] != '\n')
}

// midRune reports whether pos is inside a character of more than one
// byte, where no grapheme cluster starts.
func midRune(r Rope, pos int) bool {
	if pos <= 0 || pos >= r.Len() {
		return false
	}
	return !utf8.RuneStart(r.Slice(pos, pos+1)[0])
}

// PrevGraphemeBoundary returns the start of the grapheme cluster ending at
// pos, or 0; inside a character, the start of the cluster it is in.
func PrevGraphemeBoundary(r Rope, pos int) int {
	if pos <= 0 {
		return 0
	}
	for midRune(r, pos) {
		pos++ // the cluster ending with this character starts where pos's does
	}
	if pos == 1 || asciiPair(r.Slice(pos-2, pos)) {
		return pos - 1
	}
	start := pos - graphemeWindow
	if start < 0 {
		start = 0
	}
	// A line start is always a boundary, so the scan can begin there.
	if line := r.LineStart(r.ByteToLine(pos - 1)); line > start {
		start = line
	}
	window := r.Slice(start, pos)
	for len(window) > 0 && !utf8.RuneStart(window[0]) {
		window = window[1:]
		start++
	}
	last := start
	state := -1
	for len(window) > 0 {
		var cluster string
		cluster, window, _, state = uniseg.FirstGraphemeClusterInString(window, state)
		if len(window) > 0 {
			last += len(cluster)
		}
	}
	return last
}

// NthNextGraphemeBoundary applies NextGraphemeBoundary n times.
func NthNextGraphemeBoundary(r Rope, pos, n int) int {
	for ; n > 0; n-- {
		pos = NextGraphemeBoundary(r, pos)
	}
	return pos
}

// NthPrevGraphemeBoundary applies PrevGraphemeBoundary n times.
func NthPrevGraphemeBoundary(r Rope, pos, n int) int {
	for ; n > 0; n-- {
		pos = PrevGraphemeBoundary(r, pos)
	}
	return pos
}

// IsGraphemeBoundary reports whether pos starts a grapheme cluster.
func IsGraphemeBoundary(r Rope, pos int) bool {
	if pos <= 0 || pos >= r.Len() {
		return true
	}
	if asciiPair(r.Slice(pos-1, pos+1)) {
		return true
	}
	if midRune(r, pos) {
		return false
	}
	return NextGraphemeBoundary(r, PrevGraphemeBoundary(r, pos)) == pos
}

// EnsureGraphemeBoundaryNext moves pos forward to a grapheme boundary.
func EnsureGraphemeBoundaryNext(r Rope, pos int) int {
	if IsGraphemeBoundary(r, pos) {
		return pos
	}
	return NextGraphemeBoundary(r, pos)
}

// EnsureGraphemeBoundaryPrev moves pos backward to a grapheme boundary.
func EnsureGraphemeBoundaryPrev(r Rope, pos int) int {
	if IsGraphemeBoundary(r, pos) {
		return pos
	}
	return PrevGraphemeBoundary(r, pos)
}

// CharCategory classifies characters for word movement, as Helix does.
type CharCategory int

const (
	Whitespace CharCategory = iota
	Eol
	Word
	Punctuation
	Unknown
)

// Categorize returns the category of c.
func Categorize(c rune) CharCategory {
	switch {
	case c == '\n':
		return Eol
	case unicode.IsSpace(c):
		return Whitespace
	case IsWordChar(c):
		return Word
	case unicode.IsPunct(c) || unicode.In(c, unicode.Sm, unicode.Sc, unicode.Sk):
		return Punctuation
	}
	return Unknown
}

// IsWordChar reports whether c belongs to a word: letters, the marks
// that combine with them (as the accent of a decomposed é), digits and
// '_'.
func IsWordChar(c rune) bool {
	return c == '_' || unicode.In(c, unicode.L, unicode.M, unicode.Nd, unicode.Nl, unicode.No, unicode.Other_Alphabetic)
}

// IsWhitespace reports whether c is whitespace, line breaks included.
func IsWhitespace(c rune) bool { return unicode.IsSpace(c) }
