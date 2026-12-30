package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func files() []Item {
	var items []Item
	for _, f := range []string{"internal/editor/helix.go", "internal/editor/editor.go", "internal/app/app.go",
		"DESIGN.md", "go.mod", "internal/text/rope.go", "README"} {
		items = append(items, Item{Label: f, Value: f})
	}
	return items
}

func TestRanking(t *testing.T) {
	p := New("Files")
	p.SetItems(files())
	if p.Len() != 7 {
		t.Fatalf("an empty query matches everything, got %d", p.Len())
	}
	p.SetQuery("edhel")
	if got := p.Matches(); len(got) != 1 || got[0] != "internal/editor/helix.go" {
		t.Errorf("edhel: %v", got)
	}
	p.SetQuery("go app")
	if got := p.Matches(); len(got) != 1 || got[0] != "internal/app/app.go" {
		t.Errorf("terms in any order: %v", got)
	}
	p.SetQuery("README")
	if got := p.Matches(); len(got) != 1 {
		t.Errorf("upper case is case-sensitive: %v", got)
	}
	p.SetQuery("readme")
	if got := p.Matches(); len(got) != 1 {
		t.Errorf("lower case matches any case: %v", got)
	}
	p.SetQuery("zzz")
	if p.Len() != 0 {
		t.Error("no match")
	}
}

func TestKeys(t *testing.T) {
	p := New("Files")
	p.SetItems(files())
	for _, k := range []string{"e", "d", "i", "t"} {
		p.Key(k)
	}
	if p.Query() != "edit" {
		t.Fatalf("query %q", p.Query())
	}
	first, _ := p.Selected()
	p.Key("down")
	second, _ := p.Selected()
	if first.Label == second.Label {
		t.Error("down should move")
	}
	p.Key("up")
	p.Key("up") // wraps to the last
	last, _ := p.Selected()
	if last.Label != p.Matches()[p.Len()-1] {
		t.Errorf("up from the first wraps, got %q", last.Label)
	}
	if p.Key("enter") != Choose || p.Key("esc") != Close {
		t.Error("enter chooses, esc closes")
	}
	p.Key("backspace")
	if p.Query() != "edi" {
		t.Errorf("backspace: %q", p.Query())
	}
	p.SetQuery("zzz")
	if p.Key("enter") != Stay {
		t.Error("enter without a match does nothing")
	}
}

func TestView(t *testing.T) {
	p := New("Files")
	p.SetItems(files())
	p.SetQuery("rope")
	box, col := p.View(40, 10)
	plain := ansi.Strip(box)
	if !strings.Contains(plain, "Files") || !strings.Contains(plain, "1/7") || !strings.Contains(plain, "> rope") ||
		!strings.Contains(plain, "internal/text/rope.go") {
		t.Errorf("view:\n%s", plain)
	}
	if h := strings.Count(plain, "\n") + 1; h != 10 {
		t.Errorf("height %d", h)
	}
	if col != 8 {
		t.Errorf("cursor column %d", col)
	}
}

// Columns lines fields up by display width, leaving empty fields at a
// row's end out.
func TestColumns(t *testing.T) {
	got := Columns([][]string{
		{"main", "function", "pkg"},
		{"wörld", "variable", ""},
		{"世界", "constant", "x"},
	})
	want := []string{
		"main   function  pkg",
		"wörld  variable",
		"世界   constant  x",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// ctrl+d and ctrl+u move by the rows shown, as Helix's picker; before
// the first view, by 10.
func TestPageKeys(t *testing.T) {
	p := New("Items")
	var items []Item
	for i := 0; i < 50; i++ {
		items = append(items, Item{Label: fmt.Sprintf("item %02d", i)})
	}
	p.Ordered = true
	p.SetItems(items)
	at := func() string { it, _ := p.Selected(); return it.Label }
	p.Key("ctrl+d")
	if at() != "item 10" {
		t.Errorf("before a view: %s", at())
	}
	p.View(40, 12) // 7 rows
	p.Key("ctrl+d")
	if at() != "item 17" {
		t.Errorf("ctrl+d: %s", at())
	}
	p.Key("ctrl+u")
	p.Key("ctrl+u")
	if at() != "item 03" {
		t.Errorf("ctrl+u: %s", at())
	}
	if p.Query() != "" {
		t.Errorf("ctrl+u changed the query: %q", p.Query())
	}
	// Paging stops at the ends instead of wrapping; down still wraps.
	for i := 0; i < 10; i++ {
		p.Key("ctrl+d")
	}
	if at() != "item 49" {
		t.Errorf("ctrl+d past the end: %s", at())
	}
	p.Key("pgdown")
	if at() != "item 49" {
		t.Errorf("pgdown at the end: %s", at())
	}
	p.Key("down")
	if at() != "item 00" {
		t.Errorf("down at the end wraps: %s", at())
	}
	p.Key("ctrl+u")
	if at() != "item 00" {
		t.Errorf("ctrl+u at the top: %s", at())
	}
	p.Key("up")
	if at() != "item 49" {
		t.Errorf("up at the top wraps: %s", at())
	}
}

func TestQueryCursor(t *testing.T) {
	p := New("t")
	p.SetItems([]Item{{Label: "alpha beta"}, {Label: "gamma"}})
	keys := func(ks ...string) {
		for _, k := range ks {
			p.Key(k)
		}
	}
	keys("a", "c", "left", "b") // a|c → abc
	if p.Query() != "abc" {
		t.Errorf("query %q", p.Query())
	}
	keys("right", "right", "d", "left", "left", "backspace") // abcd, cursor after b → acd
	if p.Query() != "acd" {
		t.Errorf("query %q", p.Query())
	}
	keys("delete") // acd with the cursor after a → ad
	if p.Query() != "ad" {
		t.Errorf("query %q", p.Query())
	}
	p.SetQuery("one two three")
	keys("alt+left", "ctrl+w") // before "three": delete "two "
	if p.Query() != "one three" {
		t.Errorf("query %q", p.Query())
	}
	keys("alt+right", "x")
	if p.Query() != "one threex" {
		t.Errorf("query %q", p.Query())
	}
	// The terminal's cursor stands at the text cursor.
	p.SetQuery("ab")
	keys("left")
	if _, col := p.View(40, 10); col != 2+2+1 {
		t.Errorf("cursor column %d", col)
	}
}

func TestFreeTextAndUnchecked(t *testing.T) {
	p := New("answer")
	p.FreeText = true
	p.SetItems([]Item{{Label: "Skip"}})
	for _, k := range []string{"r", "e", "d"} {
		p.Key(k)
	}
	if p.Key("enter") != Choose || p.Query() != "red" {
		t.Errorf("free text: query %q", p.Query())
	}
	c := New("pick")
	c.Checkable, c.Unchecked = true, true
	c.SetItems([]Item{{Label: "a"}, {Label: "b"}})
	if len(c.Checked()) != 0 {
		t.Errorf("checked %v", c.Checked())
	}
	c.Key("tab")
	if got := c.Checked(); len(got) != 1 || got[0].Label != "a" {
		t.Errorf("checked %v", got)
	}
}

// A query with accents finds names with them, written composed (é) or
// decomposed (e and a combining accent, as macOS may write file names).
func TestAccentedQuery(t *testing.T) {
	for _, item := range []string{"e\u0301te\u0301.txt", "\u00e9t\u00e9.txt", "\u00c9T\u00c9.txt"} {
		for _, q := range []string{"\u00e9t\u00e9", "e\u0301te\u0301", "ete"} {
			p := New("files")
			p.SetItems([]Item{{Label: item}, {Label: "other.txt"}})
			for _, r := range q {
				p.Key(string(r))
			}
			if p.Len() != 1 {
				t.Errorf("%q on %q: %d matches", q, item, p.Len())
			}
		}
	}
	if _, ok := Score("\u00e9t\u00e9", "notes/\u00e9t\u00e9.md"); !ok {
		t.Error("Score does not match an accented query")
	}
}
