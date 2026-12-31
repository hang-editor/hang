package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/lsp/lsptest"
)

func TestDiffering(t *testing.T) {
	for _, c := range []struct{ a, b string }{
		{"one two three", "one 2 three"},
		{"abc", "abc"},
		{"", "new"},
		{"gone", ""},
		{"aä", "aö"}, // ä and ö share their first byte
		{"xäy", "xy"},
		{"aaa", "aaaa"},
	} {
		from, to, insert := differing(c.a, c.b)
		if got := c.a[:from] + insert + c.a[to:]; got != c.b {
			t.Errorf("%q to %q: %d..%d %q gives %q", c.a, c.b, from, to, insert, got)
		}
		if strings.ToValidUTF8(insert, "?") != insert {
			t.Errorf("%q to %q: insert %q splits a rune", c.a, c.b, insert)
		}
	}
}

func TestDiskChanges(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "alpha\nbeta\n", "b.txt": "bee\n"})
	a, b := filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}, DiskPoll: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	c := m.bufs[0].docs[0].srv.client
	c.Call(context.Background(), "fake/watch", hlsp.URI(dir), nil)

	// An unchanged buffer follows its file, and the server hears of it.
	os.WriteFile(a, []byte("alpha\nBETA\n"), 0o644)
	d.until("reloaded", func() bool { return m.message == "reloaded a.fake" })
	if got := m.bufs[0].ed.Text().String(); got != "alpha\nBETA\n" {
		t.Errorf("text %q", got)
	}
	if m.bufs[0].ed.Modified(m.bufs[0].saved) {
		t.Error("a reloaded buffer is not modified")
	}
	d.until("the server's copy", func() bool { return d.serverText(m.bufs[0]) == "alpha\nBETA\n" })
	d.until("didChangeWatchedFiles", func() bool {
		var ops []string
		c.Call(context.Background(), "fake/fileOps", nil, &ops)
		return strings.Join(ops, "|") == "watched Changed a.fake"
	})

	// A buffer with its own changes is kept, with a warning.
	d.press("g n i x esc")
	if m.b != m.bufs[1] {
		t.Fatal("b.txt is not shown")
	}
	os.WriteFile(b, []byte("bee and more\n"), 0o644)
	d.until("the warning", func() bool { return strings.Contains(m.message, "b.txt changed on disk") })
	if got := m.b.ed.Text().String(); got != "xbee\n" {
		t.Errorf("kept %q", got)
	}
	// :w does not replace the file's new text; :w! would.
	d.press(": w enter")
	if data, _ := os.ReadFile(b); string(data) != "bee and more\n" || !m.isError || !strings.Contains(m.message, "changed on disk") {
		t.Errorf(":w wrote %q, message %q", data, m.message)
	}
	// :reload takes the file's text, and u brings the changes back.
	d.press(": r e l o a d enter")
	if got := m.b.ed.Text().String(); got != "bee and more\n" || m.message != "reloaded 1 buffer" {
		t.Errorf("after :reload %q, %q", got, m.message)
	}
	d.press("u")
	if got := m.b.ed.Text().String(); got != "xbee\n" {
		t.Errorf("after u %q", got)
	}

	// hang's own writes are not changes from elsewhere.
	d.press(": w enter")
	d.until("written", func() bool { return strings.Contains(m.message, "written") })
	deadline := time.Now().Add(100 * time.Millisecond)
	d.until("a few checks", func() bool { return time.Now().After(deadline) })
	if !strings.Contains(m.message, "written") {
		t.Errorf("message %q after writing", m.message)
	}

	os.Remove(b)
	d.until("deleted", func() bool { return m.message == "b.txt was deleted on disk" })
}
