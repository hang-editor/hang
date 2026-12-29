package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/lsp/lsptest"
)

// driver runs commands the way Bubble Tea does, each on its own goroutine,
// and feeds their messages to Update on the test's goroutine.
type driver struct {
	t    *testing.T
	m    *Model
	msgs chan tea.Msg
}

func drive(t *testing.T, m *Model) *driver {
	return &driver{t: t, m: m, msgs: make(chan tea.Msg, 256)}
}

func (d *driver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if msg != nil {
			d.msgs <- msg
		}
	}()
}

// until delivers messages until cond holds.
func (d *driver) until(what string, cond func() bool) {
	d.t.Helper()
	timeout := time.After(10 * time.Second)
	for !cond() {
		select {
		case msg := <-d.msgs:
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, c := range batch {
					d.run(c)
				}
				continue
			}
			if _, ok := msg.(tea.QuitMsg); ok {
				continue
			}
			_, cmd := d.m.Update(msg)
			d.run(cmd)
		case <-timeout:
			d.t.Fatalf("timed out waiting for %s; message %q", what, d.m.message)
		}
	}
}

func (d *driver) press(seq string) {
	for _, k := range strings.Fields(seq) {
		_, cmd := d.m.Update(keyMsg(k))
		d.run(cmd)
	}
}

func (d *driver) serverText(b *buffer) string {
	d.t.Helper()
	var s string
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := b.docs[0].srv.client.Call(ctx, "fake/text", b.docs[0].uri, &s); err != nil {
		d.t.Fatal(err)
	}
	return s
}

func TestLanguageServer(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one bad\nmeh two\n", "b.txt": "plain\n"})
	path := filepath.Join(dir, "a.fake")
	m, err := Open([]string{path, filepath.Join(dir, "b.txt")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", lsptest.UTF16)}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init()) // Bubble Tea calls Init first
	sized(m, 50, 8)
	d.until("diagnostics", func() bool { return len(m.b.ed.Diagnostics()) == 2 })
	if len(m.bufs[1].docs) != 0 {
		t.Error("b.txt has no server")
	}

	rows := strings.Split(strings.TrimSuffix(frame(m), "\n"), "\n")
	if !strings.HasPrefix(rows[0], "●  1 ") || !strings.HasPrefix(rows[1], "▲  2 ") {
		t.Errorf("signs:\n%s", frame(m))
	}
	if !strings.Contains(rows[len(rows)-2], "●1 ▲1") {
		t.Errorf("status: %q in\n%s", rows[len(rows)-2], strings.Join(rows, "|\n"))
	}

	// Typing syncs incrementally; the server's copy follows, and new
	// diagnostics are placed in the text they were computed for.
	d.press("g g i b a d space esc")
	d.until("new diagnostics", func() bool { return len(m.b.ed.Diagnostics()) == 3 })
	if got := d.serverText(m.b); got != m.b.ed.Text().String() {
		t.Fatalf("server copy %q, editor %q", got, m.b.ed.Text().String())
	}
	ds := m.b.ed.Diagnostics()
	if ds[0].From != 0 || ds[1].From != 8 || ds[0].Message != "bad word" {
		t.Errorf("diagnostics %+v", ds)
	}

	// ] d selects the next one and the bottom row shows its message.
	d.press("] d")
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 8 || r.To() != 11 {
		t.Errorf("] d selects %+v", r)
	}
	rows = strings.Split(strings.TrimSuffix(frame(m), "\n"), "\n")
	if last := rows[len(rows)-1]; !strings.Contains(last, "fake: bad word") {
		t.Errorf("bottom row %q", last)
	}

	// Saving sends didSave with the text.
	d.press(": w enter")
	d.until("the save log", func() bool {
		log := m.b.docs[0].srv.log
		return len(log) > 0 && strings.HasPrefix(log[len(log)-1], "saved ")
	})

	// A crash restarts the server, which gets the document again.
	srv := m.b.docs[0].srv
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	srv.client.Call(ctx, "fake/crash", nil, nil)
	cancel()
	d.until("the crash", func() bool { return srv.client == nil })
	if len(m.b.ed.Diagnostics()) != 0 || !strings.Contains(m.message, "restarting") {
		t.Errorf("after the crash: %d diagnostics, %q", len(m.b.ed.Diagnostics()), m.message)
	}
	d.until("the restart", func() bool { return srv.client != nil && len(m.b.ed.Diagnostics()) == 3 })

	d.press(": l s p - i n f o enter")
	if !strings.Contains(m.message, "fake in ") || !strings.Contains(m.message, "utf-16") {
		t.Errorf(":lsp-info: %q", m.message)
	}

	// Closing the buffer closes the document; quitting stops the server.
	d.press(": b c enter")
	d.until("didClose", func() bool {
		log := srv.log
		return len(log) > 0 && log[len(log)-1] == "closed"
	})
	c := srv.client
	d.press(": q a enter")
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("quitting stops the servers")
	}
}

func TestMissingServerIsQuiet(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.go": "package a\n"})
	cfg := hlsp.ServerConfig{Name: "none", Command: []string{"hang-no-such-server"}, Files: map[string]string{".go": "go"}}
	m, _ := Open([]string{filepath.Join(dir, "a.go")}, Options{Servers: []hlsp.ServerConfig{cfg}})
	if cmd := m.Init(); cmd != nil {
		drive(t, m).run(cmd)
	}
	if len(m.b.docs) != 0 || m.isError {
		t.Errorf("an uninstalled server is skipped: %d docs, %q", len(m.b.docs), m.message)
	}
	var _ = editor.SeverityError
}

func TestLanguageServerRequests(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "use thing\nmore\n", "b.fake": "x\nthing here\n"})
	a, b := filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.fake")
	// b is opened first, so the server knows it and defines thing there.
	m, err := Open([]string{b, a}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("both documents open", func() bool {
		return len(m.bufs[0].docs) == 1 && len(m.bufs[1].docs) == 1 && m.bufs[1].docs[0].open
	})
	d.press("g n") // show a.fake
	if m.b.path != a {
		t.Fatalf("showing %s", m.b.path)
	}

	// Hover shows a box by the cursor until the next key.
	d.press("w w space k")
	d.until("hover", func() bool { return m.hover != "" })
	if f := frame(m); !strings.Contains(f, "The word **thing**") || !strings.Contains(f, "╭") {
		t.Errorf("hover popup:\n%s", f)
	}
	d.press("h")
	if m.hover != "" {
		t.Error("a key closes the hover")
	}

	// References: several, so a picker; choosing one jumps there.
	d.press("l g r")
	d.until("the references picker", func() bool { return m.picker != nil })
	if got := m.picker.Matches(); len(got) != 2 || !strings.Contains(got[0], "a.fake:1:5  use thing") {
		t.Fatalf("references %v", got)
	}
	d.press("b . f a k e enter")
	if m.b.path != b {
		t.Fatalf("jumped to %s", m.b.path)
	}
	if r := m.b.ed.Selection().PrimaryRange(); r.Head != 2 || r.Anchor != 7 {
		t.Errorf("the cursor sits at the start of the reference: %+v", r)
	}

	// Definition: one location, in the current document first.
	d.press("g p g g w g d")
	d.until("the jump", func() bool { return m.b.ed.Selection().PrimaryRange().Head == 4 })
	if m.b.path != a {
		t.Errorf("definition in %s", m.b.path)
	}
	d.press("g D")
	d.until("no declaration", func() bool { return strings.Contains(m.message, "No declaration found.") })
	d.press("g y")
	if !m.isError || !strings.Contains(m.message, "no language server offers type definition") {
		t.Errorf("unsupported: %q", m.message)
	}
}
