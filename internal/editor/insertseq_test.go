package editor

import "testing"

func TestInsertSequences(t *testing.T) {
	newEd := func() *Editor {
		e := New("", HelixModes(), "normal")
		var insert *Mode
		for _, m := range e.modes {
			if m.Name == "insert" {
				insert = m
			}
		}
		insert.Keys.MustBind("j k", NormalMode)
		return e
	}
	for _, c := range []struct{ keys, text, mode string }{
		{"i a j k", "a", "normal"},
		{"i j x", "jx", "insert"},
		{"i j j k", "j", "normal"}, // the second j starts the sequence again
		{"i j esc", "j", "normal"},
		{"i j enter", "j\n", "insert"},
	} {
		e := newEd()
		e.HandleKeys(c.keys)
		if got := e.Text().String(); got != c.text || e.Mode().Name != c.mode {
			t.Errorf("%s: text %q mode %s, want %q %s", c.keys, got, e.Mode().Name, c.text, c.mode)
		}
	}
	e := newEd()
	e.HandleKeys("i a j")
	if !e.TypingPending() || e.Text().String() != "a" {
		t.Fatalf("j should wait: %q", e.Text().String())
	}
	e.FlushPending()
	if e.TypingPending() || e.Text().String() != "aj" {
		t.Errorf("after the timeout: %q", e.Text().String())
	}
	e.HandleKeys("b")
	if e.Text().String() != "ajb" {
		t.Errorf("typing goes on: %q", e.Text().String())
	}
}
