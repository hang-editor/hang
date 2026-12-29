package app

import "testing"

func TestCommentTokens(t *testing.T) {
	for _, c := range []struct{ path, text, want string }{
		{"main.go", "x := 1\n", "// x := 1\n"},
		{"main.py", "x = 1\n", "# x = 1\n"},
		{"main.zirr", "const x = 1\n", "// const x = 1\n"},
		{"main.lua", "x = 1\n", "-- x = 1\n"},
		{"notes.txt", "x\n", "# x\n"},
	} {
		m := sized(New(c.path, c.text, Options{}), 40, 10)
		press(m, "ctrl+c")
		if got := m.b.ed.Text().String(); got != c.want {
			t.Errorf("%s: %q, want %q", c.path, got, c.want)
		}
	}
	// Languages with only block comments wrap each line.
	m := sized(New("a.css", "a {}\nb {}\n", Options{}), 40, 10)
	press(m, "x x ctrl+c")
	if got := m.b.ed.Text().String(); got != "/* a {} */\n/* b {} */\n" {
		t.Errorf("css: %q", got)
	}
	press(m, "ctrl+c")
	if got := m.b.ed.Text().String(); got != "a {}\nb {}\n" {
		t.Errorf("css undo: %q", got)
	}
}
