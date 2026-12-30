package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestIndentGuides(t *testing.T) {
	src := "fn {\n\tif {\n\t\tx\n\n\t\ty\n\t}\n}\n"
	m := sized(New("a.txt", src, Options{}), 40, 12)
	m.b.ed.SetIndent("\t")
	m.b.ed.SetTabWidth(4)
	press(m, "g e") // the cursor out of the way, on the last line
	rows := func() []string {
		lines, _ := m.renderText(m.win)
		var out []string
		for _, l := range lines[:7] {
			out = append(out, strings.TrimRight(ansi.Strip(l)[gutterWidth(m.b):], " "))
		}
		return out
	}
	if got := rows(); strings.Contains(strings.Join(got, ""), "│") {
		t.Fatalf("off by default: %q", got)
	}
	cmdline(m, "set indent-guides.render true")
	want := []string{
		"fn {",
		"│   if {",
		"│   │   x",
		"│   │", // a blank line inside the block carries its guides
		"│   │   y",
		"│   }",
		"}",
	}
	if got := rows(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("guides:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Spaces indent by their own width; a selection hides the guide.
	m = sized(New("b.txt", "a\n  b\n    c\n", Options{}), 40, 12)
	m.b.ed.SetIndent("  ")
	cmdline(m, "set indent-guides.render true")
	press(m, "g e g l")
	want = []string{"a", "│ b", "│ │ c"}
	if got := rows()[:3]; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("spaces:\n%s", strings.Join(got, "\n"))
	}
	press(m, "x") // the last line selected
	if got := rows()[2]; got != "    c" {
		t.Errorf("selected line %q", got)
	}
}
