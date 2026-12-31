package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestSoftWrap(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("alpha beta gamma ", 6)) + "\n"
	m := sized(New("a.txt", "    "+long+"short\n", Options{}), 30, 12)
	cmdline(m, "set soft-wrap.enable true")
	got := frame(m)
	for _, want := range []string{"1 ", "↪ ", "short"} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
	// No row is wider than the window.
	for _, l := range strings.Split(got, "\n") {
		if w := len([]rune(l)); w > 30 {
			t.Errorf("row of %d columns: %q", w, l)
		}
	}
	// Continued rows keep the indent: the indicator follows four spaces.
	if !strings.Contains(got, "    ↪ ") {
		t.Errorf("indent not kept:\n%s", got)
	}
	// j moves by rows: from the first row to the second, same line.
	press(m, "j")
	if line := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text())); line != 0 {
		t.Errorf("j left the wrapped line: %d", line)
	}
	press(m, "g j")
	if line := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text())); line != 1 {
		t.Errorf("g j moves by lines: %d", line)
	}
	cmdline(m, "toggle soft-wrap.enable")
	if strings.Contains(frame(m), "↪") {
		t.Error("soft wrap still shown after toggling it off")
	}
}

func TestSoftWrapScrollsByRows(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 60)) + "\n"
	m := sized(New("a.txt", long+long+long+"end\n", Options{}), 30, 8)
	cmdline(m, "set soft-wrap.enable true")
	for i := 0; i < 20; i++ {
		press(m, "j")
		if _, cur := m.renderText(m.win); cur == nil {
			t.Fatalf("cursor off screen after %d j: top %d row %d\n%s", i+1, m.win.top, m.win.topRow, frame(m))
		}
	}
	if m.win.top == 0 && m.win.topRow == 0 {
		t.Error("the window never scrolled")
	}
	press(m, "g g")
	if m.win.top != 0 || m.win.topRow != 0 {
		t.Errorf("g g: top %d row %d", m.win.top, m.win.topRow)
	}
}

func TestSoftWrapScrollCommands(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 60)) + "\n" // 6 rows at 26 columns
	m := sized(New("a.txt", long+long+long+"end\n", Options{}), 30, 9)
	cmdline(m, "set soft-wrap.enable true")
	h := m.textHeight()
	press(m, "1 0 j")
	top0 := m.win.topV()
	press(m, "ctrl+d")
	if want, _ := m.step(m.win, top0, h/2); m.win.topV() != want {
		t.Errorf("ctrl+d: top %+v, want %+v", m.win.topV(), want)
	}
	if _, cur := m.renderText(m.win); cur == nil {
		t.Errorf("ctrl+d left the cursor off screen:\n%s", frame(m))
	}
	top1 := m.win.topV()
	press(m, "z j z j")
	if want, _ := m.step(m.win, top1, 2); m.win.topV() != want {
		t.Errorf("z j: top %+v, want %+v", m.win.topV(), want)
	}
	press(m, "g g")
	if got := m.win.topV(); got != (vpos{0, 0}) {
		t.Errorf("g g to the top: %+v", got)
	}
	// z t puts the cursor's row at the top, the margin above it.
	press(m, "1 0 j z t")
	cur := m.vposOf(m.win, m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()))
	if back, _ := m.step(m.win, cur, -m.margin(h)); back != m.win.topV() {
		t.Errorf("z t: top %+v, cursor %+v", m.win.topV(), cur)
	}
	// z T goes to the row after the margin, inside the wrapped line.
	press(m, "g g ctrl+d z T")
	pos := m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text())
	if v, _ := m.step(m.win, m.win.topV(), m.margin(h)); m.vposOf(m.win, pos) != v {
		t.Errorf("z T: cursor at %+v, top %+v", m.vposOf(m.win, pos), m.win.topV())
	}
}

func TestSoftWrapShowsInlayHints(t *testing.T) {
	long := "let value = " + strings.TrimSpace(strings.Repeat("call(arg) ", 8)) + "\n"
	m := sized(New("a.txt", long, Options{}), 30, 10)
	m.b.hints = hints{version: m.b.ed.Version(), list: []hint{{at: 9, label: ": SomeType"}}}
	cmdline(m, "set soft-wrap.enable true")
	got := frame(m)
	for _, l := range strings.Split(got, "\n") {
		if w := len([]rune(l)); w > 30 {
			t.Errorf("row of %d columns: %q", w, l)
		}
	}
	// Every character of the text is still drawn, the hint only moves it.
	if n := strings.Count(got, "call(arg)"); n != 8 || !strings.Contains(got, "value: SomeType =") {
		t.Errorf("text lost around the hint (%d calls):\n%s", n, got)
	}
}

// A window that starts or ends inside a wrapped line draws the same rows
// as a window tall enough for all of it.
func TestSoftWrapDrawsTheShownRowsOfALine(t *testing.T) {
	var words []string
	for i := 0; i < 80; i++ {
		words = append(words, fmt.Sprintf("w%02d", i))
	}
	long := strings.Join(words, " ") + "\nend\n"
	m := sized(New("a.txt", long, Options{}), 30, 40)
	cmdline(m, "set soft-wrap.enable true")
	press(m, "j") // the cursor out of the long line
	all, _ := m.renderText(m.win)
	sized(m, 30, 8)
	h := m.textHeight()
	for _, top := range []int{1, 4, 7} {
		m.win.top, m.win.topRow = 0, top
		got, _ := m.renderText(m.win)
		if want := all[top : top+h]; !slices.Equal(got, want) {
			t.Errorf("from row %d:\n%s\nwant\n%s", top, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// In a very long line, typing at its start lays out only the rows shown;
// going to its end still finds the cursor's row and scrolls to it.
func TestSoftWrapLongLineLaysOutWhatIsShown(t *testing.T) {
	long := strings.Repeat("var a=function(b){return b+1};", 10_000) + "\n"
	m := sized(New("min.js", long+"end\n", Options{}), 60, 12)
	press(m, "i x esc")
	_ = m.View()
	for key, l := range m.layouts {
		if key.line == 0 && key.wrap > 0 && !l.Partial {
			t.Errorf("the long line was laid out whole: %d glyphs", len(l.Glyphs))
		}
	}
	press(m, "g l")
	if _, cur := m.renderText(m.win); cur == nil {
		t.Fatalf("the cursor at the line's end is off screen: top %+v", m.win.topV())
	}
	if m.win.top != 0 || m.win.topRow == 0 {
		t.Errorf("not scrolled into the line: top %+v", m.win.topV())
	}
	press(m, "g h")
	if m.win.topV() != (vpos{0, 0}) {
		t.Errorf("back at the start: top %+v", m.win.topV())
	}
	if !strings.HasPrefix(m.b.ed.Text().String(), "xvar a=function") || !strings.Contains(frame(m), "var a=function") {
		t.Errorf("the typed x:\n%s", frame(m))
	}
}

// Without soft wrap too, a very long line is laid out as far as the
// window shows; its end scrolls into view.
func TestLongLineWithoutWrapLaysOutWhatIsShown(t *testing.T) {
	long := strings.Repeat("var a=function(b){return b+1};", 10_000) + "\n"
	m := sized(New("min.js", long+"end\n", Options{}), 60, 12)
	cmdline(m, "set soft-wrap.enable false")
	press(m, "i x esc")
	_ = m.View()
	for key, l := range m.layouts {
		if key.line == 0 && key.wrap == 0 && !l.Partial {
			t.Errorf("the long line was laid out whole: %d glyphs", len(l.Glyphs))
		}
	}
	press(m, "g l")
	if _, cur := m.renderText(m.win); cur == nil || m.win.left == 0 {
		t.Fatalf("the line's end is off screen: left %d", m.win.left)
	}
	if !strings.Contains(frame(m), "return b+1};") {
		t.Errorf("the line's end:\n%s", frame(m))
	}
	press(m, "g h")
	if m.win.left != 0 || !strings.Contains(frame(m), "xvar a=") && !strings.Contains(frame(m), "var a=function") {
		t.Errorf("back at the start: left %d\n%s", m.win.left, frame(m))
	}
}

// Typing in a long line lays out and counts columns again only from the
// change on; what shows is what a layout of the whole line would show.
func TestTypingInLongLineDrawsAsAfresh(t *testing.T) {
	long := strings.Repeat("word 世界 e\u0301 🇩🇪 \tx-y ", 300)
	for _, wrap := range []bool{true, false} {
		m := sized(New("a.txt", "head\n"+long+"\nend\n", Options{}), 40, 12)
		if !wrap {
			cmdline(m, "set soft-wrap.enable false")
		}
		press(m, "j g l i")
		fresh := func(step string) {
			t.Helper()
			got := frame(m)
			m.layouts, m.lastLayouts = nil, nil
			m.win.b.colMarks.ok = false
			if want := frame(m); got != want {
				t.Fatalf("wrap %v, %s:\n%s\nlaid out afresh:\n%s", wrap, step, got, want)
			}
		}
		for i, s := range []string{"a", " ", "世", "b", "\u0301", "🇩", "🇪", " ", "\t", "z"} {
			press(m, keysOfText(s))
			fresh(fmt.Sprintf("typed %d %q", i, s))
		}
		press(m, "backspace backspace backspace")
		fresh("deleted")
		press(m, "esc b b i")
		press(m, keysOfText("mid 世"))
		fresh("typed further back")
		press(m, "esc g h i q")
		fresh("typed at the start")
	}
}
