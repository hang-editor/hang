package keys

import (
	"strings"
	"testing"
)

func feedAll(m *Machine, root *Keymap, opts Options, seq string) Result {
	var r Result
	for _, k := range Sequence(seq) {
		r = m.Feed(root, k, opts)
	}
	return r
}

func TestSubmapsCountsAndRegisters(t *testing.T) {
	root := New("normal")
	root.MustBind("w", "word")
	root.MustBind("g e", "file end")
	root.MustBind("space f", "files")
	opts := Options{Counts: true, RegisterKey: `"`}
	var m Machine

	if r := feedAll(&m, root, opts, "3 w"); r.Outcome != Run || r.Command != "word" || r.Count != 3 {
		t.Fatalf("count: %+v", r)
	}
	if r := feedAll(&m, root, opts, `" a 1 0 g e`); r.Outcome != Run || r.Command != "file end" || r.Count != 10 || r.Register != "a" {
		t.Fatalf("register and count: %+v", r)
	}
	if r := m.Feed(root, "g", opts); r.Outcome != Pending || m.Pending() == nil || m.Pending().Name != "g" {
		t.Fatalf("submap should be pending: %+v", r)
	}
	if r := m.Feed(root, "esc", opts); r.Outcome != Cancelled || m.Pending() != nil {
		t.Fatalf("esc should close the submap: %+v", r)
	}
	if r := feedAll(&m, root, opts, "g x"); r.Outcome != Unbound || strings.Join(r.Keys, " ") != "g x" {
		t.Fatalf("unbound key in submap: %+v", r)
	}
	if r := m.Feed(root, "0", opts); r.Outcome != Unbound {
		t.Fatalf("a leading 0 is no count: %+v", r)
	}
}

func TestStickySubmap(t *testing.T) {
	root := New("normal")
	view := New("view")
	view.Sticky = true
	view.MustBind("j", "scroll down")
	if err := root.BindSubmap("Z", view); err != nil {
		t.Fatal(err)
	}
	var m Machine
	r := feedAll(&m, root, Options{}, "Z j j")
	if r.Outcome != Run || r.Command != "scroll down" || m.Pending() != view {
		t.Fatalf("sticky submap should stay open: %+v", r)
	}
	if r := m.Feed(root, "esc", Options{}); r.Outcome != Cancelled || m.Pending() != nil {
		t.Fatalf("esc should leave the sticky submap: %+v", r)
	}
}

func TestConflictsAreErrors(t *testing.T) {
	root := New("normal")
	root.MustBind("g e", "file end")
	if err := root.Bind("g", "something"); err == nil {
		t.Error("binding a command over a submap should fail")
	}
	if err := root.Bind("g e x", "deeper"); err == nil {
		t.Error("binding through a command should fail")
	}
	if err := root.Bind("g e", "again"); err == nil {
		t.Error("binding a bound key twice should fail")
	}
	if err := root.Rebind("g", "goto"); err != nil {
		t.Fatal(err)
	}
	if b, _ := root.Lookup("g"); b.Command != "goto" {
		t.Error("Rebind should replace the submap")
	}
}

func TestParentFallback(t *testing.T) {
	normal := New("normal")
	normal.MustBind("w", "word")
	normal.MustBind("v", "select mode")
	sel := New("select")
	sel.Parent = normal
	sel.MustBind("v", "normal mode")
	var m Machine
	if r := m.Feed(sel, "w", Options{}); r.Command != "word" {
		t.Errorf("select should fall back to normal: %+v", r)
	}
	if r := m.Feed(sel, "v", Options{}); r.Command != "normal mode" {
		t.Errorf("select's own binding should win: %+v", r)
	}
}

func TestUnbind(t *testing.T) {
	root := New("normal")
	root.MustBind("g e", "file end")
	root.MustBind("g g", "file start")
	if err := root.Unbind("g e"); err != nil {
		t.Fatal(err)
	}
	if err := root.Unbind("x y"); err != nil {
		t.Errorf("unbinding an unbound key: %v", err)
	}
	g, _ := root.Lookup("g")
	if _, ok := g.Submap.Lookup("e"); ok || len(g.Submap.Entries()) != 1 {
		t.Errorf("g e should be gone: %+v", g.Submap.Entries())
	}
}

func TestMacroNotation(t *testing.T) {
	keys := []string{"w", "d", "esc", "alt+s", "<", "space", "é"}
	s := FormatMacro(keys)
	if s != "wd<esc><alt+s><<><space>é" {
		t.Errorf("format %q", s)
	}
	back, err := ParseMacro(s)
	if err != nil || strings.Join(back, " ") != strings.Join(keys, " ") {
		t.Errorf("parse %q: %v %v", s, back, err)
	}
	helix, err := ParseMacro("x<C-w><A-s><ret><lt>")
	if err != nil || strings.Join(helix, " ") != "x ctrl+w alt+s enter <" {
		t.Errorf("helix notation: %v %v", helix, err)
	}
	if _, err := ParseMacro("a<esc"); err == nil {
		t.Error("an unclosed < is an error")
	}
}

// A count can go after a submap's key, unless the submap binds the digit.
func TestCountInsideSubmap(t *testing.T) {
	root := New("normal")
	root.MustBind("g g", "top")
	root.MustBind("g 1", "one")
	opts := Options{Counts: true}
	for _, c := range []struct {
		seq     string
		outcome Outcome
		command Command
		count   int
	}{
		{"g 3 g", Run, "top", 3},
		{"g 2 0 g", Run, "top", 20},
		{"2 g 3 g", Run, "top", 23},
		{"g 1", Run, "one", 0},
		{"g 0", Unbound, nil, 0},
		{"g 3 esc", Cancelled, nil, 0},
	} {
		var m Machine
		r := feedAll(&m, root, opts, c.seq)
		if r.Outcome != c.outcome || r.Command != c.command || r.Count != c.count {
			t.Errorf("%s: %+v", c.seq, r)
		}
	}
}
