package editor

import "testing"

func TestJoinCommentTokens(t *testing.T) {
	for _, c := range []struct {
		tokens     []string
		text, keys string
		want       string
	}{
		{[]string{"//"}, "// one\n// two\n", "J", "// one two\n"},
		{[]string{"//"}, "  // one\n  //   two\n", "J", "  // one two\n"},
		{[]string{"//"}, "x := 1\n// two\n", "J", "x := 1 // two\n"},
		{[]string{"//"}, "// one\n// two\n// three\n", "% J", "// one two three\n"},
		{[]string{"//", "///"}, "/// doc\n/// more\n", "J", "/// doc more\n"},
		{[]string{"//", "///"}, "// a\n/// b\n", "J", "// a /// b\n"},
		{nil, "// one\n// two\n", "J", "// one // two\n"},
	} {
		e := NewHelix(c.text)
		e.SetCommentTokens(CommentTokens{Line: c.tokens})
		e.HandleKeys(c.keys)
		if got := e.Text().String(); got != c.want {
			t.Errorf("%q on %q with %v: %q, want %q", c.keys, c.text, c.tokens, got, c.want)
		}
	}
}
