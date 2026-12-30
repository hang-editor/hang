package app

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// hangMark is hang's mark, the bat hanging from its bar, as in
// assets/terminal/hang-mark.txt.
var hangMark = []string{
	"▀▀▀▀▀▀▀▀█▀█▀▀▀▀▀▀▀▀",
	"▄    ▄  █▄█  ▄    ▄",
	"█▄ ▄██ █████ ██▄ ▄█",
	"███████████████████",
	" ▀████▀█████▀████▀ ",
	"   ▀▀  █▄█▄█  ▀▀   ",
	"       █▀ ▀█       ",
}

// startSteps are the start screen's first steps.
var startSteps = [][2]string{
	{"space f", "open a file"},
	{"space o", "open a recent file"},
	{"space ?", "find a command"},
	{":tutor", "learn the keys"},
	{":q", "quit"},
}

// showsStart reports whether win shows the start screen: hang's only
// buffer is the empty scratch buffer it starts with when opened without
// a file.
func (m *Model) showsStart(win *window) bool {
	b := win.b
	return len(m.bufs) == 1 && b.path == "" && b.term == nil && b.ed.Text().Len() == 0 &&
		!b.ed.Modified(b.saved) && !b.ed.Mode().Insert
}

// drawStart draws the start screen over a window's empty rows, centred,
// when there is room for it; the first row, the cursor's, stays.
func (m *Model) drawStart(lines []string, gw, textWidth int) {
	var rows []string
	for _, l := range hangMark {
		rows = append(rows, styleStartMark.Render(l))
	}
	rows = append(rows, "")
	for _, s := range startSteps {
		rows = append(rows, styleStartKey.Render(s[0]+strings.Repeat(" ", 9-len(s[0])))+styleHint.Render(s[1]))
	}
	width := 0
	for _, r := range rows {
		width = max(width, ansi.StringWidth(r))
	}
	top := (len(lines) - len(rows)) / 2
	if textWidth < width+2 || top < 1 {
		return
	}
	left := (textWidth - width) / 2
	for i, r := range rows {
		var g row
		g.add(strings.Repeat(" ", gw-2)+"~", &styleGutter, gw-1)
		g.add(" "+strings.Repeat(" ", left), &stylePlain, left+1)
		pad := max(textWidth-left-ansi.StringWidth(r), 0)
		lines[top+i] = g.String() + r + stylePlain.Render(strings.Repeat(" ", pad))
	}
}
