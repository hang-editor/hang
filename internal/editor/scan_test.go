package editor

import (
	"math/rand/v2"
	"testing"
	"unicode/utf8"

	"github.com/hang-editor/hang/internal/text"
)

// The pair finders give the same on a string as on a rope, at every
// position, in text with wide and multi-byte characters.
func TestFindersOnStrings(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"(", ")", "[", "]", "{", "}", "<", ">", "\"", "'", "`", "a", " ", "é", "漢", "😀", "\n"}
	for range 300 {
		var s string
		for range r.IntN(40) + 1 {
			s += pieces[r.IntN(len(pieces))]
		}
		rope, str := text.NewRope(s), textString(s)
		for pos := 0; pos < len(s); pos++ {
			if !utf8.RuneStart(s[pos]) {
				continue
			}
			for n := 1; n <= 3; n++ {
				for _, ch := range "([{<\"'`" {
					open, close := pairOf(ch)
					check := func(what string, f func(runes) (int, bool)) {
						p1, ok1 := f(rope)
						p2, ok2 := f(str)
						if p1 != p2 || ok1 != ok2 {
							t.Fatalf("%s %q at %d, n %d in %q: rope %d %v, string %d %v", what, ch, pos, n, s, p1, ok1, p2, ok2)
						}
					}
					check("open", func(t runes) (int, bool) { return findNthOpen(t, open, close, pos, n) })
					check("close", func(t runes) (int, bool) { return findNthClose(t, open, close, pos, n) })
					check("next", func(t runes) (int, bool) { return findNthNextRune(t, ch, pos, n) })
					check("prev", func(t runes) (int, bool) { return findNthPrevRune(t, ch, pos, n) })
				}
			}
		}
	}
}
