package app

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"slices"
	"strings"
	"testing"
)

// gutterNumbers are the line numbers drawn on the first rows.
func gutterNumbers(m *Model, rows int) []string {
	var out []string
	for _, row := range strings.Split(frame(m), "\n")[:rows] {
		out = append(out, strings.Fields(row)[0])
	}
	return out
}

func TestRelativeLineNumbers(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&sb, "l%d\n", i)
	}
	m := sized(New("a.txt", sb.String(), Options{}), 40, 12)
	press(m, "3 j")
	if got := gutterNumbers(m, 6); !slices.Equal(got, []string{"1", "2", "3", "4", "5", "6"}) {
		t.Errorf("absolute: %v", got)
	}
	cmdline(m, "set line-number relative")
	if got := gutterNumbers(m, 6); !slices.Equal(got, []string{"3", "2", "1", "4", "1", "2"}) {
		t.Errorf("relative: %v", got)
	}
	press(m, "i")
	if got := gutterNumbers(m, 3); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Errorf("insert mode is absolute: %v", got)
	}
	press(m, "esc")

	// Folded lines do not count, as j does not stop on them.
	press(m, "g g")
	m.b.ed.FoldLines(5, 6) // l5 and l6 behind l4
	press(m, "5 j")        // l1 l2 l3 l4, then past the fold to l7
	if l, _ := cursorLineCol(m); l != 7 {
		t.Fatalf("5 j went to line %d, want 7", l)
	}
	if got := gutterNumbers(m, 6); !slices.Equal(got, []string{"5", "4", "3", "2", "1", "8"}) {
		t.Errorf("relative with a fold: %v", got)
	}
	// Other windows keep absolute numbers, as in Helix.
	cmdline(m, "vsplit")
	for _, w := range m.windows() {
		if w == m.win {
			continue
		}
		lines, _ := m.renderText(w)
		if first := strings.Fields(ansi.Strip(lines[0]))[0]; first != "1" {
			t.Errorf("an unfocused window numbers its first line %s", first)
		}
	}
	if err := m.setOption("line-number", "sideways"); err == nil {
		t.Error("an unknown value is refused")
	}
	if _, got := m.completeCommandLine(":", "set line-number r"); !slices.Equal(got, []string{"relative"}) {
		t.Errorf("completion: %v", got)
	}
}
