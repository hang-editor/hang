package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func files() []Item {
	var items []Item
	for _, f := range []string{"internal/editor/helix.go", "internal/editor/editor.go", "internal/app/app.go",
		"docs/design.md", "go.mod", "internal/text/rope.go", "README"} {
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
