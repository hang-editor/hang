package text

import (
	"testing"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Inside a character of several bytes there is no grapheme boundary: the
// boundary functions answer with the clusters' starts, as uniseg tells
// them for the whole text.
func TestBoundariesInsideCharacters(t *testing.T) {
	for _, s := range []string{"a\t🇩🇪é🇩🇪世", "e\u0301x", "🇩🇪🇩🇪", "日本語\n世界", "x👩\u200d💻y"} {
		r := NewRope(s)
		starts := map[int]bool{len(s): true}
		var ends []int
		state, p := -1, 0
		for rest := s; rest != ""; {
			var c string
			starts[p] = true
			c, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
			p += len(c)
			ends = append(ends, p)
		}
		for pos := 0; pos <= len(s); pos++ {
			if got := IsGraphemeBoundary(r, pos); got != starts[pos] {
				t.Errorf("%q: boundary at %d is %v", s, pos, got)
			}
			prev, next := 0, len(s)
			for q := pos - 1; q >= 0; q-- {
				if starts[q] {
					prev = q
					break
				}
			}
			for _, e := range ends {
				if e > pos {
					next = e
					break
				}
			}
			if got := PrevGraphemeBoundary(r, pos); got != prev && !(pos < len(s) && !utf8.RuneStart(s[pos]) && got == prevStart(starts, pos)) {
				t.Errorf("%q: previous boundary from %d is %d, want %d", s, pos, got, prev)
			}
			inside := pos < len(s) && !utf8.RuneStart(s[pos])
			if got := NextGraphemeBoundary(r, pos); (starts[pos] || inside) && got != next {
				t.Errorf("%q: next boundary from %d is %d, want %d", s, pos, got, next)
			}
			if got, want := EnsureGraphemeBoundaryPrev(r, pos), prevStart(starts, pos); got != want {
				t.Errorf("%q: boundary at or before %d is %d, want %d", s, pos, got, want)
			}
		}
	}
}

func prevStart(starts map[int]bool, pos int) int {
	for !starts[pos] {
		pos--
	}
	return pos
}
