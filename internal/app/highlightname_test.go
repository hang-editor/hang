package app

import "testing"

func TestHighlightNameAndJumplistClear(t *testing.T) {
	m := New("a.go", "package main\n\nfunc f() {}\n", Options{})
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 40, 8)
	d.until("lexed", func() bool { return len(m.b.hl.In(0, 7)) > 0 })
	cmdline(m, "highlight-name")
	if m.message != "keyword" {
		t.Errorf("on package: %q", m.message)
	}
	press(m, "g e")
	cmdline(m, "tree-sitter-highlight-name") // Helix's name
	if m.message != "keyword" {
		t.Errorf("on func: %q", m.message)
	}
	press(m, "g g g l")
	cmdline(m, "highlight-name")
	if m.message == "" {
		t.Error("nothing said at the line end")
	}

	press(m, "g e g g") // two jumps
	if len(m.win.jumps.All()) == 0 {
		t.Fatal("no jumps recorded")
	}
	cmdline(m, "jumplist-clear")
	if n := len(m.win.jumps.All()); n != 0 {
		t.Errorf("%d jumps left", n)
	}
}
