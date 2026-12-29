package editor

import "testing"

func TestSurroundMessages(t *testing.T) {
	for _, c := range []struct{ name, text, keys, want string }{
		{"not found", "abc\n", "m d (", "Surround pair not found around all cursors"},
		{"ambiguous", "\"a\"\n", "m d \"", "Cursor on ambiguous surround pair"},
		{"overlap", "(ab\ncd)\n", "l C m d (", "Cursors overlap for a single surround pair range"},
		{"replace not found", "abc\n", "m r (", "Surround pair not found around all cursors"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := NewHelix(c.text)
			e.HandleKeys(c.keys)
			if e.Message != c.want || !e.IsError {
				t.Errorf("message %q (error %v), want %q", e.Message, e.IsError, c.want)
			}
		})
	}
}
