package app

import (
	"code.knabel.dev/zirric-lang/hang/internal/config"
	"strings"
	"testing"
)

func TestCursorLine(t *testing.T) {
	applyTheme(themes[DefaultTheme])
	// tokyonight's statusBg, #292e42, as a background
	const bg = "48;2;41;46;66"
	m := sized(New("a.txt", "one\ntwo\nthree\nfour\n", Options{}), 40, 10)
	press(m, "j")
	if strings.Contains(textRow(m, 1), bg) {
		t.Fatal("off by default, as in Helix")
	}
	cmdline(m, "set cursorline true")
	lit := func() []int {
		var rows []int
		for y := 0; y < 4; y++ {
			if strings.Contains(textRow(m, y), bg) {
				rows = append(rows, y)
			}
		}
		return rows
	}
	if got := lit(); len(got) != 1 || got[0] != 1 {
		t.Errorf("lit rows %v, want the cursor's [1]", got)
	}
	// Every cursor's line is lit.
	press(m, "C")
	if got := lit(); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Errorf("with two cursors %v, want [1 2]", got)
	}
	// Other windows are not.
	cmdline(m, "vsplit")
	for _, w := range m.windows() {
		if w == m.win {
			continue
		}
		lines, _ := m.renderText(w)
		for y, l := range lines[:4] {
			if strings.Contains(l, bg) {
				t.Errorf("unfocused window lights row %d", y)
			}
		}
	}

	// The theme's cursorLine role colors it, and indentGuide the guides.
	defer applyTheme(themes[DefaultTheme])
	m = sized(New("b.txt", "  a\nb\n", Options{}), 40, 10)
	m.b.ed.SetIndent("  ")
	cmdline(m, "set indent-guides.render true")
	cmdline(m, "set cursorline true")
	press(m, "j")
	if err := m.configTheme(config.Theme{Colors: map[string]string{"cursorLine": "#ff0000", "indentGuide": "#00ff00"}}); err != nil {
		t.Fatal(err)
	}
	row := textRow(m, 1)
	if !strings.Contains(row, "48;2;255;0;0") {
		t.Errorf("cursorLine role unused: %q", row)
	}
	if row := textRow(m, 0); !strings.Contains(row, "38;2;0;255;0") {
		t.Errorf("indentGuide role unused: %q", row)
	}
}
