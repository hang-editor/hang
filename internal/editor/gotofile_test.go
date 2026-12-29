package editor

import "testing"

func TestPathAround(t *testing.T) {
	for _, c := range []struct {
		line string
		at   int
		want string
	}{
		{"see ./a/b.go for more", 6, "./a/b.go"},
		{"see ./a/b.go.", 5, "./a/b.go"},
		{`import "fmt/x"`, 9, "fmt/x"},
		{"main.go:12:3: error", 2, "main.go:12:3"},
		{"open (https://x.org/a?b=c) now", 10, "https://x.org/a?b=c"},
		{"two  spaces", 4, ""},
		{"größe.txt", 1, "größe.txt"},
	} {
		if got := pathAround(c.line, c.at); got != c.want {
			t.Errorf("%q at %d: %q, want %q", c.line, c.at, got, c.want)
		}
	}
}
