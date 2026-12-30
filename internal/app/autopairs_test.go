package app

import "testing"

func TestAutoPairs(t *testing.T) {
	m := New("a.go", "f\n", Options{})
	press(m, "A ( x ) esc")
	if got := m.b.ed.Text().String(); got != "f(x)\n" {
		t.Errorf("with auto-pairs: %q", got)
	}
	cmdline(m, "set auto-pairs false")
	press(m, "A [ esc")
	if got := m.b.ed.Text().String(); got != "f(x)[\n" {
		t.Errorf("without auto-pairs: %q", got)
	}
}
