package editor

import (
	"strings"
	"testing"
)

func TestRepeatLastInsert(t *testing.T) {
	for _, c := range []struct{ text, keys, want string }{
		{"ab\ncd\n", "i x esc j .", "xab\ncxd\n"}, // after esc the cursor is past the x
		{"ab\ncd\n", "A ! esc j .", "ab!\ncd!\n"},
		{"one two\n", "c X Y esc w .", "XYXYtwo\n"}, // c replaces what w selected
		{"a\n", "o b esc 2 .", "a\nb\nb\nb\n"},
		{"ab\ncd\n", "i x esc j l .", "xab\ncdx\n"},
		{"ab ab\n", "\" a y i z esc w .", "zzab ab\n"}, // w selects the rest of the word
		{"ab\n", "i x esc v l .", "xxab\n"},
	} {
		e := NewHelix(c.text)
		for _, k := range strings.Fields(c.keys) {
			e.HandleKey(k)
		}
		if got := e.Text().String(); got != c.want {
			t.Errorf("%q on %q: %q, want %q", c.keys, c.text, got, c.want)
		}
	}
	e := NewHelix("a\n")
	e.HandleKey(".")
	if !e.IsError {
		t.Error(". with nothing to repeat says nothing")
	}
}
