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
