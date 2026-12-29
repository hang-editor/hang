package app

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestGotoFileSplit(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "see b.txt\n", "b.txt": "bee\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 12)
	press(m, "w w ; ctrl+w f")
	if n := len(m.windows()); n != 2 || filepath.Base(m.b.path) != "b.txt" {
		t.Fatalf("hsplit: %d windows, %q (%s)", n, m.b.path, m.message)
	}
	if root := m.nodeOf(m.win).parent; root == nil || root.vertical {
		t.Errorf("ctrl+w f should split horizontally")
	}
	press(m, "ctrl+w q")
	press(m, "g h w w ; ctrl+w F")
	if n := len(m.windows()); n != 2 || filepath.Base(m.b.path) != "b.txt" {
		t.Fatalf("vsplit: %d windows, %q", n, m.b.path)
	}
	if root := m.nodeOf(m.win).parent; root == nil || !root.vertical {
		t.Errorf("ctrl+w F should split vertically")
	}
}

func TestSuspend(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{}), 40, 10)
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("no command")
	}
	found := false
	var walk func(msg tea.Msg)
	walk = func(msg tea.Msg) {
		switch msg := msg.(type) {
		case tea.SuspendMsg:
			found = true
		case tea.BatchMsg:
			for _, c := range msg {
				if c != nil {
					walk(c())
				}
			}
		}
	}
	walk(cmd())
	if !found {
		t.Error("ctrl+z did not suspend")
	}
}
