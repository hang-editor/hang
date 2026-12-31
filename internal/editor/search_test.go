package editor

import (
	"slices"
	"strings"
	"testing"
)

// The next match is found from the cursor on, with ^ and \b seeing the
// text before it, and wraps around to the first.
func TestSearchNext(t *testing.T) {
	for _, c := range []struct {
		text, keys string
		want       []int // the starts of the matches n goes to, in order
		wrapped    int   // the index into want where it wraps
	}{
		{"ab\nxab ab\nab\n", "/ ^ a b enter", []int{10, 0, 10}, 1},
		{"cat concat cat\n", "/ \\ b c a t \\ b enter", []int{11, 0, 11}, 1},
		{"aaa aaa\n", "/ a a enter", []int{4, 0, 4}, 1},
	} {
		e := NewHelix(c.text)
		for _, k := range strings.Fields(c.keys) {
			e.HandleKey(k)
		}
		var got []int
		for i := range c.want {
			if i > 0 {
				e.Message = ""
				e.HandleKey("n")
			}
			got = append(got, e.Selection().PrimaryRange().From())
			if wrapped := strings.Contains(e.Message, "Wrapped"); wrapped != (i == c.wrapped) {
				t.Errorf("%q in %q, match %d: wrapped %v", c.keys, c.text, i, wrapped)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q in %q: matches at %v, want %v", c.keys, c.text, got, c.want)
		}
	}
}
