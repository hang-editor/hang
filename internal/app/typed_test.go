package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedCommands(t *testing.T) {
	m := sized(New("a.txt", "one\ntwo\nthree\n", Options{}), 60, 12)
	line := func() int {
		tx := m.b.ed.Text()
		return tx.ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(tx))
	}
	press(m, ": g o t o space 3 enter")
	if line() != 2 {
		t.Errorf(":goto 3 went to line %d", line()+1)
	}
	press(m, ": g space 1 enter")
	if line() != 0 {
		t.Errorf(":g 1 went to line %d", line()+1)
	}
	press(m, ": e c h o space h i space t h e r e enter")
	if m.message != "hi there" {
		t.Errorf("echo: %q", m.message)
	}
	press(m, "d d : e a r l i e r space 2 enter")
	if got := m.b.ed.Text().String(); got != "one\ntwo\nthree\n" {
		t.Errorf("earlier: %q", got)
	}
	press(m, ": l a t enter")
	if got := m.b.ed.Text().String(); got != "ne\ntwo\nthree\n" {
		t.Errorf("later: %q", got)
	}
	press(m, "g g : c h a r enter")
	if !strings.Contains(m.message, `"n" (U+006E) Dec 110 Hex 6e`) {
		t.Errorf("char: %q", m.message)
	}
	press(m, ": e n c o d i n g enter")
	if m.message != "utf-8" {
		t.Errorf("encoding: %q", m.message)
	}
	n := len(m.bufs)
	press(m, ": n enter")
	if len(m.bufs) != n+1 || m.b.path != "" {
		t.Errorf(":new: %d buffers, %q", len(m.bufs), m.b.path)
	}
	press(m, ": v n e w enter")
	if len(m.windows()) != 2 {
		t.Errorf(":vnew: %d windows", len(m.windows()))
	}
	press(m, ": p w d enter")
	if !strings.HasPrefix(m.message, "Current working directory is ") {
		t.Errorf("pwd: %q", m.message)
	}
	press(m, ": n o p e enter")
	if !m.isError {
		t.Error("unknown commands still fail")
	}
}

func TestCloseOthersAndForcedWrite(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"), filepath.Join(dir, "c.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 12)
	shown := m.b
	press(m, "g n i x esc g p") // b.txt is modified
	if m.b != shown {
		t.Fatalf("back on %q", m.b.path)
	}
	press(m, ": b c o enter")
	if !m.isError || len(m.bufs) != 3 {
		t.Fatalf("bco should refuse the unsaved buffer: %q, %d buffers", m.message, len(m.bufs))
	}
	press(m, ": b c o ! enter")
	if len(m.bufs) != 1 || m.b != shown {
		t.Fatalf("bco!: %d buffers, %q", len(m.bufs), m.b.path)
	}
	// :w! creates missing folders.
	target := filepath.Join(dir, "new", "deep", "a.txt")
	press(m, ": w ! space "+strings.Join(strings.Split(target, ""), " ")+" enter")
	if data, err := os.ReadFile(target); err != nil || string(data) != "a\n" {
		t.Errorf(":w! %v %q (%s)", err, data, m.message)
	}
	// :cq quits with status 1.
	press(m, ": c q enter")
	if !m.quitting || m.ExitCode() != 1 {
		t.Errorf(":cq: quitting %v code %d", m.quitting, m.ExitCode())
	}
}
