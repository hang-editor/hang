package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/lsp/lsptest"
)

// Inline completions (as GitHub Copilot sends them) join the completion
// menu as items like the others.
func TestInlineCompletionsInMenu(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_INLINE=1")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 20)
	d.until("the server", func() bool { return len(m.b.docs) > 0 && m.b.docs[0].open && m.b.docs[0].srv.client != nil })
	d.press("i x space = space f o")
	inlineAt := func() int {
		if m.comp == nil {
			return -1
		}
		return slices.IndexFunc(m.comp.shown, func(i int) bool { return m.comp.items[i].Inline })
	}
	d.until("the inline item", func() bool { return inlineAt() >= 0 })
	it := m.comp.items[m.comp.shown[inlineAt()]]
	if it.Label != "x = foinline_done() …" || it.Detail != "fake" {
		t.Errorf("item %q, detail %q", it.Label, it.Detail)
	}
	if f := frame(m); !strings.Contains(f, "x = foinline_done() …") {
		t.Errorf("menu:\n%s", f)
	}
	for m.comp.selected != inlineAt() {
		d.press("tab")
	}
	d.press("enter")
	if got := m.b.ed.Text().String(); got != "x = foinline_done()\n\tnext()\n" {
		t.Errorf("text %q", got)
	}
	c := m.b.docs[0].srv.client
	d.until("the accept command", func() bool {
		var ops []string
		c.Call(context.Background(), "fake/fileOps", nil, &ops)
		return slices.Contains(ops, "accepted inline")
	})
}

// A server of every file comes after the file's own servers and gets the
// language id they send; excluded files do not get it.
func TestGlobalServer(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n", "b.py": "y\n", "c.skip": "z\n"})
	global := lsptest.Config(".none")
	global.Name, global.Files = "everywhere", map[string]string{"*": "", "!.skip": ""}
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.py"), filepath.Join(dir, "c.skip")},
		Options{Servers: []hlsp.ServerConfig{global, lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	docs := func(name string) string {
		for _, b := range m.bufs {
			if filepath.Base(b.path) == name {
				var out []string
				for _, d := range b.docs {
					out = append(out, d.srv.cfg.Name+":"+d.lang)
				}
				return strings.Join(out, " ")
			}
		}
		return "?"
	}
	d.until("the servers", func() bool { return docs("a.fake") != "" && docs("b.py") != "" })
	if got := docs("a.fake"); got != "fake:fake everywhere:fake" {
		t.Errorf("a.fake: %s", got)
	}
	if got := docs("b.py"); got != "everywhere:python" {
		t.Errorf("b.py: %s", got)
	}
	if got := docs("c.skip"); got != "" {
		t.Errorf("c.skip: %s", got)
	}
}

// :lsp-restart starts servers installed since the file was opened.
func TestRestartFindsNewServers(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n"})
	cfg := lsptest.Config(".fake")
	exe := cfg.Command[0]
	cfg.Command[0] = filepath.Join(t.TempDir(), "fake-ls") // not installed yet
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	if len(m.b.docs) != 0 {
		t.Fatal("a server that is not installed should not be used")
	}
	d.press(": " + keysOfText("lsp-restart") + " enter")
	if !strings.Contains(m.message, "no language server") {
		t.Errorf("message %q", m.message)
	}
	if err := os.Symlink(exe, cfg.Command[0]); err != nil {
		t.Fatal(err)
	}
	d.press(": " + keysOfText("lsp-restart") + " enter")
	if m.message != "Starting fake" {
		t.Errorf("message %q", m.message)
	}
	d.until("the server", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	// Again: the same server restarts, no second one.
	d.press(": " + keysOfText("lsp-restart") + " enter")
	d.until("the restart", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
}

// :lsp-stop stops the buffer's servers, or those named: their diagnostics
// go, edits do not start them again, and :lsp-restart does.
func TestLSPStop(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "bad\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 10)
	d.until("the diagnostic", func() bool { return len(m.b.ed.Diagnostics()) == 1 })
	name := m.b.docs[0].srv.cfg.Name

	d.press(": " + keysOfText("lsp-stop nothing-of-that-name") + " enter")
	if !m.isError || m.message != "no language server to stop" || len(m.b.docs) != 1 {
		t.Fatalf("a name the buffer has no server of: %q, %d servers", m.message, len(m.b.docs))
	}
	d.press(": " + keysOfText("lsp-stop "+name) + " enter")
	if len(m.b.docs) != 0 || len(m.b.ed.Diagnostics()) != 0 || len(m.servers) != 0 {
		t.Fatalf("after :lsp-stop: %d servers, %d diagnostics", len(m.b.docs), len(m.b.ed.Diagnostics()))
	}
	d.press("i " + keysOfText("x") + " esc")
	d.run(m.Init())
	if len(m.b.docs) != 0 {
		t.Errorf("an edit started the server again")
	}
	d.press(": " + keysOfText("lsp-stop") + " enter")
	if !m.isError || m.message != "no language server to stop" {
		t.Errorf("nothing left to stop: %q", m.message)
	}
	d.press(": " + keysOfText("lsp-restart") + " enter")
	d.until("the server again", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open && len(m.b.ed.Diagnostics()) == 1 })
}
