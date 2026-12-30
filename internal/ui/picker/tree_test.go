package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func treePicker() *Picker {
	p := New("symbols")
	p.Tree = true
	p.SetItems([]Item{
		{Label: "Server", Depth: 0},
		{Label: "Start", Depth: 1},
		{Label: "inner", Depth: 2},
		{Label: "Stop", Depth: 1},
		{Label: "main", Depth: 0},
	})
	return p
}

func TestTreeOpensAndCloses(t *testing.T) {
	p := treePicker()
	if got := strings.Join(p.Matches(), " "); got != "Server main" {
		t.Fatalf("closed: %s", got)
	}
	p.Key("right")
	if got := strings.Join(p.Matches(), " "); got != "Server Start Stop main" {
		t.Errorf("opened: %s", got)
	}
	p.Key("down")
	p.Key("right")
	if got := strings.Join(p.Matches(), " "); got != "Server Start inner Stop main" {
		t.Errorf("opened Start: %s", got)
	}
	p.Key("down") // inner
	p.Key("left") // a leaf: to its parent
	if it, _ := p.Selected(); it.Label != "Start" {
		t.Errorf("left from a leaf selected %s", it.Label)
	}
	p.Key("left") // closes Start
	if got := strings.Join(p.Matches(), " "); got != "Server Start Stop main" {
		t.Errorf("closed Start: %s", got)
	}
	view, _ := p.View(40, 10)
	view = ansi.Strip(view)
	if !strings.Contains(view, "▾ Server") || !strings.Contains(view, "  ▸ Start") || !strings.Contains(view, "    Stop") {
		t.Errorf("view:\n%s", view)
	}
	// Typing searches every item, inside closed ones too.
	p.Key("i")
	p.Key("n")
	if got := strings.Join(p.Matches(), " "); got != "inner main" && got != "inner" {
		t.Errorf("query: %s", got)
	}
}

func TestTreeOpenReveals(t *testing.T) {
	p := treePicker()
	p.Reveal(2)
	if it, _ := p.Selected(); it.Label != "inner" {
		t.Errorf("selected %s; shown %v", it.Label, p.Matches())
	}
}

func TestTreeLazyChildren(t *testing.T) {
	type node struct{ name string }
	a, b := &node{"a"}, &node{"b"}
	p := New("callers")
	p.Tree = true
	p.SetItems([]Item{{Label: "a", Value: a, Lazy: true}, {Label: "b", Value: b, Lazy: true}})
	if p.Key("right") != Expand {
		t.Fatal("right on a lazy item does not ask for its children")
	}
	child := &node{"a1"}
	if !p.AddChildren(a, []Item{{Label: "a1", Value: child, Lazy: true}}) {
		t.Fatal("no parent found")
	}
	if got := strings.Join(p.Matches(), " "); got != "a a1 b" {
		t.Errorf("after adding: %s", got)
	}
	if it, _ := p.Selected(); it.Value != a {
		t.Errorf("selected %v", it.Value)
	}
	p.Key("down")
	if p.Key("right") != Expand {
		t.Error("a child is lazy too")
	}
	// No children: a leaf, and right does nothing more.
	p.AddChildren(child, nil)
	if p.Key("right") != Stay {
		t.Error("a leaf still expands")
	}
	view, _ := p.View(30, 8)
	if v := ansi.Strip(view); !strings.Contains(v, "▾ a") || !strings.Contains(v, "    a1") || !strings.Contains(v, "▸ b") {
		t.Errorf("view:\n%s", v)
	}
}

func TestTreeOpenTop(t *testing.T) {
	p := New("variables")
	p.Tree, p.OpenTop = true, true
	p.SetItems([]Item{
		{Label: "Server", Depth: 0},
		{Label: "Start", Depth: 1},
		{Label: "inner", Depth: 2},
		{Label: "Globals", Depth: 0, Lazy: true},
	})
	if got := strings.Join(p.Matches(), " "); got != "Server Start Globals" {
		t.Errorf("the top level opened: %s", got)
	}
}
