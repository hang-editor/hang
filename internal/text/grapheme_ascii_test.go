package text

import (
	"math/rand/v2"
	"testing"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// The grapheme boundary functions agree with uniseg's segmentation of the
// whole text, in ASCII next to CR LF, combining marks, emoji and flags,
// where the fast path for ASCII must step aside.
func TestGraphemeBoundariesMixed(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	pieces := []string{"a", "b", " ", "\r", "\n", "\r\n", "\u0301", "é", "👍", "\U0001F3FD", "\u200d", "🇩", "🇪", "\t", "漢"}
	for range 2000 {
		var s string
		for range r.IntN(20) + 1 {
			s += pieces[r.IntN(len(pieces))]
		}
		boundary := map[int]bool{0: true}
		for pos, rest, state := 0, s, -1; len(rest) > 0; {
			var c string
			c, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
			pos += len(c)
			boundary[pos] = true
		}
		rope := NewRope(s)
		for pos := 0; pos <= len(s); pos++ {
			if pos < len(s) && !utf8.RuneStart(s[pos]) {
				continue
			}
			if got := IsGraphemeBoundary(rope, pos); got != boundary[pos] {
				t.Fatalf("IsGraphemeBoundary(%q, %d) = %v", s, pos, got)
			}
			if !boundary[pos] {
				continue
			}
			next, prev := len(s), 0
			for p := pos + 1; p <= len(s); p++ {
				if boundary[p] {
					next = p
					break
				}
			}
			for p := pos - 1; p >= 0; p-- {
				if boundary[p] {
					prev = p
					break
				}
			}
			if got := NextGraphemeBoundary(rope, pos); got != next {
				t.Fatalf("NextGraphemeBoundary(%q, %d) = %d, want %d", s, pos, got, next)
			}
			if got := PrevGraphemeBoundary(rope, pos); pos > 0 && got != prev {
				t.Fatalf("PrevGraphemeBoundary(%q, %d) = %d, want %d", s, pos, got, prev)
			}
		}
	}
}
