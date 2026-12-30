package editor

import "testing"

func TestCommentObject(t *testing.T) {
	goTokens := CommentTokens{Line: []string{"//"}, Block: []BlockComment{{"/*", "*/"}}}
	for _, c := range []struct {
		name, text, keys, want string
		tokens                 CommentTokens
	}{
		{"line run, inside", "x := 1\n// one\n// two\ny := 2\n", "j j m i c", "one\n// two", goTokens},
		{"line run, around", "x := 1\n// one\n// two\ny := 2\n", "j m a c", "// one\n// two\n", goTokens},
		{"indented", "\t// note\n", "l l m i c", "note", goTokens},
		{"after code, inside", "x := 1 // why\n", "g l m i c", "why", goTokens},
		{"after code, around", "x := 1 // why\n", "g l m a c", "// why", goTokens},
		{"block, inside", "a /* the reason */ b\n", "5 l m i c", "the reason", goTokens},
		{"block, around", "a /* the reason */ b\n", "5 l m a c", "/* the reason */", goTokens},
		{"block over lines", "/*\n  first\n  second\n*/\n", "j m i c", "first\n  second", goTokens},
		{"unknown language uses #", "# note\n", "l l m i c", "note", CommentTokens{}},
		{"another language's tokens", "-- lua\n", "l l m a c", "-- lua\n", CommentTokens{Line: []string{"--"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := NewHelix(c.text)
			e.SetCommentTokens(c.tokens)
			e.HandleKeys(c.keys)
			r := e.Selection().PrimaryRange()
			if got := e.Text().Slice(r.From(), r.To()); got != c.want {
				t.Errorf("selected %q, want %q", got, c.want)
			}
		})
	}
	// Outside comments, nothing changes: code before a trailing comment,
	// and code after a block comment ended.
	for _, c := range []struct{ text, keys string }{{"x := 1 // why\n", "l"}, {"/* a */ b\n", "8 l"}, {"plain\n", ""}} {
		e := NewHelix(c.text)
		e.SetCommentTokens(goTokens)
		e.HandleKeys(c.keys)
		before := e.Selection().PrimaryRange()
		e.HandleKeys("m i c")
		if e.Selection().PrimaryRange() != before {
			t.Errorf("%q after %q: the selection changed", c.text, c.keys)
		}
	}
}
