package cmdargs

import (
	"reflect"
	"testing"
)

func TestCut(t *testing.T) {
	for _, c := range []struct {
		line string
		n    int
		args []string
		rest string
	}{
		{"", 1, nil, ""},
		{"  a  b   c d ", 1, []string{"a"}, "b   c d"},
		{`"a b" c  d`, 1, []string{"a b"}, "c  d"},
		{`'a "b' c`, 1, []string{`a "b`}, "c"},
		{`"a \"b\" \\ \n" c`, 1, []string{`a "b" \ \n`}, "c"},
		{`C:\a\b c`, 2, []string{`C:\a\b`, "c"}, ""},
		{`"" x`, 1, []string{""}, "x"},
		{`"open`, 1, []string{"open"}, ""},
		{"a b", 0, nil, "a b"},
	} {
		args, rest := Cut(c.line, c.n)
		if !reflect.DeepEqual(args, c.args) || rest != c.rest {
			t.Errorf("Cut(%q, %d) = %q, %q; want %q, %q", c.line, c.n, args, rest, c.args, c.rest)
		}
	}
	if got := Split(`a "b c" 'd'`); !reflect.DeepEqual(got, []string{"a", "b c", "d"}) {
		t.Errorf("Split: %q", got)
	}
}

// What Line writes, Cut reads back: every argument but the last as
// one, the last as the rest of the line.
func TestLineReadsBack(t *testing.T) {
	for _, args := range [][]string{
		{"a b", "c  d"},
		{"", "x"},
		{`"q"`, `say "hi"`},
		{`'s`, ""},
		{`back\slash`, `C:\dir`},
	} {
		line := Line("cmd", args, false)
		want := append([]string(nil), args...)
		for len(want) > 1 && want[len(want)-1] == "" {
			want = want[:len(want)-1] // left out
		}
		got, rest := Cut(line[len("cmd"):], len(want)-1)
		got = append(got, rest)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q → %q → %q", args, line, got)
		}
	}
	if got := Line("write", []string{"my file.txt"}, true); got != `write "my file.txt"` {
		t.Errorf("quoted last: %q", got)
	}
	if got := Line("write", []string{""}, true); got != "write" {
		t.Errorf("empty: %q", got)
	}
}
