package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestJumpsAcrossBuffers(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree\n", "b.txt": "uno\ndos\n"})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 10)
	press := func(keys string) {
		for _, k := range strings.Fields(keys) {
			m.Update(keyMsg(k))
		}
	}
	cursor := func() int { return m.b.ed.Selection().PrimaryRange().Head }

	press("j g n") // a at line two, then b
	if m.b.path != b {
		t.Fatalf("showing %s", m.b.path)
	}
	press("ctrl+o")
	if m.b.path != a || m.b.ed.Selection().PrimaryRange().From() != 4 {
		t.Errorf("back in a at two: %s %d", m.b.path, cursor())
	}
	press("tab")
	if m.b.path != b {
		t.Errorf("forward to b: %s", m.b.path)
	}

	// Edits in a since the jump move it.
	press("g p g g i x x esc g e ctrl+o ctrl+o")
	if got := m.b.ed.Text().String(); got != "xxone\ntwo\nthree\n" || m.b.path != a {
		t.Fatalf("text %q in %s", got, m.b.path)
	}

	// Each window has its own list.
	press(": v s enter")
	before := m.b.ed.Selection()
	press("ctrl+o")
	if after := m.b.ed.Selection(); after.PrimaryRange() != before.PrimaryRange() || m.b.path != a {
		t.Errorf("the new window has no jumps yet: %+v, was %+v", after, before)
	}

	// A jump to a closed buffer says so.
	press("ctrl+w q g n : b c enter")
	if len(m.bufs) != 1 {
		t.Fatalf("buffers %d", len(m.bufs))
	}
	for i := 0; i < 5 && !m.isError; i++ {
		press("ctrl+o")
	}
	if !m.isError || !strings.Contains(m.message, "closed") {
		t.Errorf("closed: %q", m.message)
	}
}
