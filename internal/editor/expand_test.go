package editor

import "testing"

func TestExpandByBrackets(t *testing.T) {
	e := NewHelix("  f(a, [b c], \"d e\")\nnext\n")
	e.HandleKeys("f b ;")
	selected := func() string {
		r := e.Selection().PrimaryRange()
		return e.Text().Slice(r.From(), r.To())
	}
	steps := []string{"b c", "[b c]", "a, [b c], \"d e\"", "(a, [b c], \"d e\")", "f(a, [b c], \"d e\")",
		"  f(a, [b c], \"d e\")", "  f(a, [b c], \"d e\")\n", "  f(a, [b c], \"d e\")\nnext\n"}
	for _, want := range steps {
		e.ExpandByBrackets()
		if got := selected(); got != want {
			t.Fatalf("expanded to %q, want %q", got, want)
		}
	}
	e.ExpandByBrackets() // the whole text cannot grow
	if n := len(e.expansions); n != len(steps) {
		t.Errorf("%d expansions remembered, want %d", n, len(steps))
	}
	// alt+i walks back.
	for i := len(steps) - 2; i >= 0; i-- {
		e.HandleKeys("alt+i")
		if got := selected(); got != steps[i] {
			t.Fatalf("shrunk to %q, want %q", got, steps[i])
		}
	}
	e.HandleKeys("alt+i")
	if got := selected(); got != "b" {
		t.Errorf("back at the start: %q", got)
	}

	// A selection that no longer contains the remembered one forgets them.
	e.ExpandByBrackets()
	e.HandleKeys("j alt+i")
	if len(e.expansions) != 0 || selected() == "b c" {
		t.Errorf("after moving: %d remembered, selected %q", len(e.expansions), selected())
	}

	// Quotes count as pairs.
	e = NewHelix("say \"d e\" now\n")
	e.HandleKeys("f d ;")
	e.ExpandByBrackets()
	if got := e.Text().Slice(e.Selection().PrimaryRange().From(), e.Selection().PrimaryRange().To()); got != "d e" {
		t.Errorf("inside quotes: %q", got)
	}
}
