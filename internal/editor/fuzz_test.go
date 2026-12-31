package editor

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// fuzzKeys are the keys FuzzKeys presses: every printable key, so most of
// the keymap and every menu is reached, and the named and modified keys
// that are bound.
var fuzzKeys = func() []string {
	var ks []string
	for r := '!'; r <= '~'; r++ {
		ks = append(ks, string(r))
	}
	ks = append(ks, "space", "esc", "enter", "backspace", "delete", "tab", "shift+tab",
		"left", "right", "up", "down", "home", "end", "pgup", "pgdown",
		"ctrl+a", "ctrl+b", "ctrl+c", "ctrl+d", "ctrl+e", "ctrl+f", "ctrl+i", "ctrl+k", "ctrl+o",
		"ctrl+r", "ctrl+s", "ctrl+u", "ctrl+v", "ctrl+w", "ctrl+x", "alt+.", "alt+;", "alt+o",
		"alt+i", "alt+n", "alt+p", "alt+s", "alt+-", "alt+_", "alt+(", "alt+)", "alt+c", "alt+C",
		"alt+d", "alt+J", "alt+K", "alt+u", "alt+U", "alt+`", "alt+:", "alt+,", "alt+x", "é", "日")
	return ks
}()

// FuzzKeys presses keys on a text and checks after every key that the
// editor did not panic and that its selections lie within the text, on
// boundaries between characters.
func FuzzKeys(f *testing.F) {
	f.Add("one two\nthree four\n", []byte("wwdxyp"))
	f.Add("a\tb\n日本語 é\n\n", []byte{0x10, 0x49, 0x5e, 0x61, 0x62})
	f.Add("fn main() {\n\tprintln(\"hi\")\n}\n", []byte("mi(%s.c"))
	f.Add("one\r\ntwo\r\n\r\nthree\r\n", []byte("xjoab\x10Jdp"))
	f.Fuzz(func(t *testing.T, s string, presses []byte) {
		if !utf8.ValidString(s) || len(s) > 2000 || len(presses) > 200 {
			t.Skip()
		}
		e := NewHelix(s)
		e.SetLineEnding("") // as the file's first line break
		// The text's length picks a soft wrap width, or none (the presses
		// stay as the corpus recorded them); a second editor takes its
		// layouts and columns from sources, as the app gives them, and
		// must stay with the first.
		wrap := 0
		if w := len(s) % 5; w > 0 {
			wrap = 2 + w*3
		}
		e.SetSoftWrap(wrap)
		sourced := NewHelix(s)
		sourced.SetLineEnding("")
		sourced.SetSoftWrap(wrap)
		sourced.SetLayoutSource(func(line, width, tab, untilRow, untilPos int) Layout {
			return LayoutLinePart(sourced.Text(), line, width, tab, nil, untilRow, untilPos)
		})
		sourced.SetColumns(markedColumns{sourced})
		// A text with CRLF line breaks only keeps them.
		crlf := strings.Contains(s, "\r\n") && !loneLF(s) && !strings.Contains(strings.ReplaceAll(s, "\r\n", ""), "\r")
		var pressed []string
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic after %q on %q: %v", pressed, s, r)
			}
		}()
		digits := 0
		for _, b := range presses {
			k := fuzzKeys[int(b)%len(fuzzKeys)]
			// Counts stay below 100: a count of millions makes as many
			// lines or cursors, which is slow, not wrong.
			if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
				if digits++; digits > 2 {
					continue
				}
			} else if k == "." && digits > 0 {
				// A repeat with a count multiplies an insert's lines
				// count-fold that many times over.
				continue
			} else {
				digits = 0
			}
			// Nor does the text grow without end: a repeat (.) of an
			// insert with a count opens that many lines at every cursor,
			// multiplying both.
			if e.Text().Len() > 100_000 || len(e.Selection().Ranges) > 1000 {
				break
			}
			pressed = append(pressed, k)
			e.HandleKey(k)
			e.TakeEffects()
			sourced.HandleKey(k)
			sourced.TakeEffects()
			if err := checkSelection(e); err != nil {
				t.Fatalf("after %q on %q: %v", strings.Join(pressed, " "), s, err)
			}
			if sourced.Text().String() != e.Text().String() || !reflect.DeepEqual(sourced.Selection(), e.Selection()) {
				t.Fatalf("after %q on %q, wrap %d: with layout and column sources %v, without %v", strings.Join(pressed, " "), s, wrap, sourced.Selection(), e.Selection())
			}
			if crlf && loneLF(e.Text().String()) {
				t.Fatalf("after %q on %q: a line feed without a carriage return in %q", strings.Join(pressed, " "), s, e.Text().String())
			}
		}
	})
}

// markedColumns counts columns from marks every few graphemes along the
// line, as the app's column marks do, for FuzzKeys.
type markedColumns struct{ e *Editor }

func (c markedColumns) Column(pos int) int {
	return VisualColumn(c.e.Text(), pos, c.e.TabWidth())
}

func (c markedColumns) MarkBefore(start, end, col int) ColumnMark {
	_, marks := VisualColumnMarks(c.e.Text(), ColumnMark{Pos: start}, end, c.e.TabWidth(), 3)
	best := ColumnMark{Pos: start}
	for _, m := range marks {
		if m.Col <= col {
			best = m
		}
	}
	return best
}

func loneLF(s string) bool {
	return strings.Count(s, "\n") != strings.Count(s, "\r\n")
}

func checkSelection(e *Editor) error {
	sel, txt := e.Selection(), e.Text()
	if len(sel.Ranges) == 0 {
		return fmt.Errorf("no selection")
	}
	if sel.Primary < 0 || sel.Primary >= len(sel.Ranges) {
		return fmt.Errorf("primary %d of %d ranges", sel.Primary, len(sel.Ranges))
	}
	str := txt.String()
	for _, r := range sel.Ranges {
		for _, p := range []int{r.Anchor, r.Head} {
			if p < 0 || p > len(str) {
				return fmt.Errorf("range %+v outside the text of %d bytes", r, len(str))
			}
			if p < len(str) && !utf8.RuneStart(str[p]) {
				return fmt.Errorf("range %+v inside a character", r)
			}
		}
	}
	return nil
}

// Deleting forward in insert mode keeps a selection that ends after a
// wide character on a character boundary.
func TestDeleteForwardKeepsWideCharacters(t *testing.T) {
	e := NewHelix("本語")
	for _, k := range []string{"i", "left", "delete"} {
		e.HandleKey(k)
	}
	if got := e.Text().String(); got != "語" {
		t.Fatalf("text %q", got)
	}
	if r := e.Selection().PrimaryRange(); r.From() != 0 || r.To() != len("語") {
		t.Errorf("selection %+v, want it around 語", r)
	}
}
