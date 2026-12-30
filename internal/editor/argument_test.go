package editor

import "testing"

func TestArgumentObject(t *testing.T) {
	for _, c := range []struct{ name, text, keys, want string }{
		{"first, inside", "f(alpha, beta)\n", "3 l m i a", "alpha"},
		{"first, around", "f(alpha, beta)\n", "3 l m a a", "alpha, "},
		{"middle", "f(a, bb, c)\n", "5 l m i a", "bb"},
		{"middle, around", "f(a, bb, c)\n", "5 l m a a", "bb, "},
		{"last, around", "f(a, bb, c)\n", "9 l m a a", ", c"},
		{"only one", "f(x)\n", "2 l m a a", "x"},
		{"nested commas", "f(g(1, 2), \"a,b\", [3, 4])\n", "1 1 l m i a", `"a,b"`},
		{"whole nested call", "f(g(1, 2), y)\n", "2 l m i a", "g(1, 2)"},
		{"inside the nested call", "f(g(1, 2), y)\n", "7 l m i a", "2"},
		{"over lines", "call(\n\tone,\n\ttwo,\n)\n", "j l m a a", "one,\n\t"},
		{"on a comma", "f(a, b)\n", "3 l m i a", "a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := NewHelix(c.text)
			e.HandleKeys(c.keys)
			r := e.Selection().PrimaryRange()
			if got := e.Text().Slice(r.From(), r.To()); got != c.want {
				t.Errorf("selected %q, want %q", got, c.want)
			}
		})
	}
	// Outside brackets, or in empty ones, nothing changes.
	for _, s := range []string{"plain words\n", "f()\n"} {
		e := NewHelix(s)
		e.HandleKeys("2 l")
		before := e.Selection()
		e.HandleKeys("m i a")
		if e.Selection().PrimaryRange() != before.PrimaryRange() {
			t.Errorf("%q: the selection changed", s)
		}
	}
}
