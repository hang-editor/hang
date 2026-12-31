package app

import (
	"path/filepath"
	"strings"
	"testing"
)

// Every view draws in a tiny window, with the cursor on the screen.
func TestTinyWindows(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one two\n\tthree 😀 wide 漢字\n" + strings.Repeat("long ", 50) + "\n", "b.txt": "x\n"})
	setups := []string{"", "ctrl+w v", "ctrl+w s ctrl+w v", "space f", "space b", ":", "/ o", "space e", "space ?", "ctrl+w v ctrl+w v ctrl+w v ctrl+w v"}
	for _, s := range setups {
		for w := 1; w <= 12; w++ {
			for h := 1; h <= 6; h++ {
				m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
				if err != nil {
					t.Fatal(err)
				}
				sized(m, 80, 24)
				d := drive(t, m)
				d.press(s)
				sized(m, w, h)
				for _, keys := range []string{"", "j j l l w"} {
					d.press(keys)
					if c := m.View().Cursor; c != nil && (c.X < 0 || c.X >= w || c.Y < 0 || c.Y >= h) {
						t.Fatalf("%q at %dx%d: cursor at %d,%d", s, w, h, c.X, c.Y)
					}
					_ = frame(m)
				}
				m.Close()
			}
		}
	}
}
