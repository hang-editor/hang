package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// rulerCells lists the text columns (from 0) of a frame row whose
// background is the ruler's.
func rulerCells(t *testing.T, m *Model, y int) []int {
	t.Helper()
	applyTheme(themes[DefaultTheme])
	row := textRow(m, y)
	var cols []int
	gw := gutterWidth(m.b)
	// Walk the row: a cell whose sequence before it sets the ruler's
	// background (#1f2335 is tokyonight's surface).
	const bg = "48;2;31;35;53"
	x, on := 0, false
	p := ansi.NewParser()
	state := byte(0)
	for len(row) > 0 {
		seq, width, n, newState := ansi.DecodeSequence(row, state, p)
		state = newState
		if width == 0 && strings.HasPrefix(seq, "\x1b[") {
			if strings.Contains(seq, bg) {
				on = true
			} else if strings.Contains(seq, "48;") || seq == "\x1b[m" || seq == "\x1b[0m" {
				on = false
			}
		}
		if width > 0 {
			if on && x >= gw {
				cols = append(cols, x-gw)
			}
			x += width
		}
		row = row[n:]
	}
	return cols
}

func TestRulers(t *testing.T) {
	m := New("a.txt", "short\n"+strings.Repeat("x", 20)+"\n", Options{})
	sized(m, 40, 6)
	if got := rulerCells(t, m, 0); len(got) != 0 {
		t.Fatalf("rulers without the option: %v", got)
	}
	press(m, ": s e t space r u l e r s space 8 , 1 2 enter")
	if m.isError {
		t.Fatal(m.message)
	}
	for y := range 4 { // past a short line, over text, past the end of the file
		if got := rulerCells(t, m, y); len(got) != 2 || got[0] != 7 || got[1] != 11 {
			t.Errorf("row %d: ruler cells %v", y, got)
		}
	}
	if stripped := ansi.Strip(textRow(m, 1)); !strings.Contains(stripped, strings.Repeat("x", 20)) {
		t.Errorf("the text under a ruler: %q", stripped)
	}
	press(m, ": s e t space r u l e r s space x enter")
	if !m.isError {
		t.Error("rulers x was accepted")
	}
	press(m, "esc : s e t space r u l e r s enter")
	if len(m.rulers) != 0 {
		t.Errorf("an empty value clears them: %v", m.rulers)
	}
}

func TestRulerFromEditorConfig(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".editorconfig": "root = true\n[*]\nmax_line_length = 10\n",
		"a.txt":         "one\n",
	})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 6)
	if got := rulerCells(t, m, 0); len(got) != 1 || got[0] != 9 {
		t.Errorf("ruler cells %v", got)
	}
}

func textRow(m *Model, y int) string {
	lines, _ := m.renderText(m.win)
	return lines[y]
}
