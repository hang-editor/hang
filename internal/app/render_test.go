package app

import (
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// Every view draws in a tiny window, down to none at all, within it,
// with the cursor on the screen.
func TestTinyWindows(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one two\n\tthree 😀 wide 漢字\n" + strings.Repeat("long ", 50) + "\n", "b.txt": "x\n"})
	setups := []string{"", "ctrl+w v", "ctrl+w s ctrl+w v", "space f", "space b", ":", "/ o", "space e", "space ?", "ctrl+w v ctrl+w v ctrl+w v ctrl+w v",
		"space", "space g", "g", ": " + keysOfText("sh echo hello there world") + " enter", ": " + keysOfText(strings.Repeat("x", 100))}
	for _, s := range setups {
		for w := 0; w <= 12; w++ {
			for h := 0; h <= 6; h++ {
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
					v := m.View()
					if c := v.Cursor; c != nil && (c.X < 0 || c.X >= w || c.Y < 0 || c.Y >= h) {
						t.Fatalf("%q at %dx%d: cursor at %d,%d", s, w, h, c.X, c.Y)
					}
					lines := strings.Split(v.Content, "\n")
					if len(lines) > h && v.Content != "" { // "" is no lines, not one

						t.Fatalf("%q at %dx%d: %d lines", s, w, h, len(lines))
					}
					for i, l := range lines {
						if lw := lipgloss.Width(l); lw > w {
							t.Fatalf("%q at %dx%d: line %d is %d wide", s, w, h, i, lw)
						}
					}
					_ = frame(m)
				}
				m.Close()
			}
		}
	}
}
