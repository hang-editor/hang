package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestWhitespaceRender(t *testing.T) {
	m := sized(New("a.txt", "a b\n\tc\u00a0d\nend", Options{}), 40, 10)
	m.b.ed.SetTabWidth(4)
	press(m, "g e g l") // the cursor on the last line's end
	rows := func() []string {
		lines, _ := m.renderText(m.win)
		var out []string
		for _, l := range lines[:2] {
			out = append(out, strings.TrimRight(ansi.Strip(l)[gutterWidth(m.b):], " "))
		}
		return out
	}
	if got := rows(); got[0] != "a b" || got[1] != "    c\u00a0d" {
		t.Fatalf("off by default: %q", got)
	}
	cmdline(m, "set whitespace.render all")
	want := []string{"a·b⏎", "→   c⍽d⏎"}
	if got := rows(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("rendered %q, want %q", got, want)
	}
	if err := m.setOption("whitespace.render", "some"); err == nil {
		t.Error("an unknown value is refused")
	}
}
