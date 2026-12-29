package editor

import "testing"

func TestViews(t *testing.T) {
	e := NewHelix("one two three\n")
	e.HandleKeys("w w") // selects "two "
	e.SwitchView(1)     // a split starts with the same selection
	if got := markExtents(e.Text(), e.Selection()); got != "one |two |three\n" {
		t.Fatalf("new view: %q", got)
	}
	e.HandleKeys("g l") // view 1 moves to the line end
	e.SwitchView(0)
	if got := markExtents(e.Text(), e.Selection()); got != "one |two |three\n" {
		t.Errorf("view 0 keeps its selection: %q", got)
	}
	e.HandleKeys("g h i > > space esc") // edits in view 0 move view 1's
	if got := markExtents(e.Text(), e.ViewSelection(1)); got != ">> one two thre|e|\n" {
		t.Errorf("view 1 follows the edit: %q", got)
	}
	e.HandleKeys("u")
	if got := markExtents(e.Text(), e.ViewSelection(1)); got != "one two thre|e|\n" {
		t.Errorf("view 1 follows undo: %q", got)
	}
	e.CloseView(1)
	if got := markExtents(e.Text(), e.ViewSelection(1)); got != markExtents(e.Text(), e.Selection()) {
		t.Errorf("a closed view is forgotten: %q", got)
	}
}
