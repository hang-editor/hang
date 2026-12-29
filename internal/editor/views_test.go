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

func TestDiagnostics(t *testing.T) {
	e := NewHelix("one bad two bad three\n")
	e.SetDiagnostics([]Diagnostic{{From: 12, To: 15, Severity: SeverityError, Message: "second"}, {From: 4, To: 7, Severity: SeverityWarning, Message: "first"}})
	if ds := e.Diagnostics(); ds[0].Message != "first" {
		t.Fatal("diagnostics are sorted")
	}
	e.HandleKeys("] d")
	if got := markExtents(e.Text(), e.Selection()); got != "one |bad| two bad three\n" {
		t.Errorf("] d: %q", got)
	}
	e.HandleKeys("] d ] d") // wraps
	if got := markExtents(e.Text(), e.Selection()); got != "one |bad| two bad three\n" {
		t.Errorf("] d wraps: %q", got)
	}
	e.HandleKeys("[ d") // the one starting before the cursor, reversed
	if r := e.Selection().PrimaryRange(); r.Anchor != 7 || r.Head != 4 {
		t.Errorf("[ d: %+v", r)
	}
	e.HandleKeys("[ d") // none before: wraps to the last
	if r := e.Selection().PrimaryRange(); r.Anchor != 15 || r.Head != 12 {
		t.Errorf("[ d wraps: %+v", r)
	}
	e.HandleKeys("g h i x x esc") // diagnostics move with edits
	if ds := e.Diagnostics(); ds[0].From != 6 || ds[1].From != 14 || ds[1].To != 17 {
		t.Errorf("moved: %+v", ds)
	}
	e.HandleKeys("[ D")
	if r := e.Selection().PrimaryRange(); r.From() != 6 {
		t.Errorf("[ D: %+v", r)
	}
}
