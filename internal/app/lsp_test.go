package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/syntax"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"typefox.dev/lsp"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/editor"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/lsp/lsptest"
	"github.com/hang-editor/hang/internal/ui/picker"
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
	// The condition may also turn true outside the update loop, as a
	// server's answer reaching a goroutine of the test: check it again
	// now and then, not only after messages.
	recheck := time.NewTicker(10 * time.Millisecond)
	defer recheck.Stop()
	for !cond() {
		select {
		case <-recheck.C:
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

	// A server that ran a while before crashing restarts, however many
	// crashes came before.
	srv.restarts, srv.started = maxRestarts, time.Now().Add(-2*stableServer)
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	srv.client.Call(ctx, "fake/crash", nil, nil)
	cancel()
	d.until("the second crash", func() bool { return srv.client == nil })
	if !strings.Contains(m.message, "restarting in 1s") {
		t.Errorf("after a crash of a stable server: %q", m.message)
	}
	d.until("the second restart", func() bool { return srv.client != nil && len(m.b.ed.Diagnostics()) == 3 })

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
	if f := frame(m); !strings.Contains(f, "The word thing.") || !strings.Contains(f, "╭") {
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
	d.press("g p g g w")
	beforeDef := m.b.ed.Selection().PrimaryRange()
	d.press("g d")
	d.until("the jump to use", func() bool { r := m.b.ed.Selection().PrimaryRange(); return r.Anchor == 3 && r.Head == 0 })
	if m.b.path != a {
		t.Errorf("definition in %s", m.b.path)
	}
	d.press("ctrl+o")
	if r := m.b.ed.Selection().PrimaryRange(); r != beforeDef {
		t.Errorf("ctrl+o goes back to where g d was pressed: %+v, was %+v", r, beforeDef)
	}
	d.press("g D")
	d.until("no declaration", func() bool { return strings.Contains(m.message, "No declaration found.") })
	d.press("g y")
	if !m.isError || !strings.Contains(m.message, "no language server offers type definition") {
		t.Errorf("unsupported: %q", m.message)
	}
}

func TestCompletion(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "alpha alpine beta\n\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 16)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	line := func() string { return strings.Split(m.b.ed.Text().String(), "\n")[1] }
	shown := func() []string {
		var out []string
		for _, i := range m.comp.shown {
			out = append(out, m.comp.items[i].Label)
		}
		return out
	}

	// Two characters of a word open the menu, filtered by what was typed.
	d.press("j i a")
	if m.comp != nil {
		t.Fatal("one character does not open the menu")
	}
	d.press("l")
	d.until("the menu", func() bool { return m.comp != nil })
	if got := shown(); len(got) != 2 || got[0] != "alpha" && got[0] != "alpine" {
		t.Fatalf("shown %v", got)
	}
	if f := frame(m); !strings.Contains(f, "alpine") || !strings.Contains(f, "variable") {
		t.Errorf("menu drawn:\n%s", f)
	}
	d.press("p i")
	if got := shown(); len(got) != 1 || got[0] != "alpine" {
		t.Errorf("refiltered %v", got)
	}
	d.press("tab enter")
	if line() != "alpine" || m.comp != nil || !m.b.ed.Mode().Insert {
		t.Errorf("accepted: %q, still in insert", line())
	}

	// enter without a selection closes the menu and makes a new line.
	d.press("space b e")
	d.until("the menu again", func() bool { return m.comp != nil })
	d.press("enter")
	if m.comp != nil || !strings.Contains(m.b.ed.Text().String(), "alpine be\n") {
		t.Errorf("enter passes through: %q", m.b.ed.Text().String())
	}

	// ctrl+x asks by hand; a snippet selects its placeholder, which typing
	// replaces.
	d.press("ctrl+x")
	d.until("the manual menu", func() bool { return m.comp != nil })
	d.press("s n i")
	if got := shown(); len(got) != 1 || got[0] != "snip" {
		t.Fatalf("snippet shown %v", got)
	}
	d.press("tab enter x")
	if l := strings.Split(m.b.ed.Text().String(), "\n")[2]; l != "snip(x)" {
		t.Errorf("snippet: %q", l)
	}

	// A trigger character asks again, with members (still inside the
	// parentheses, where the snippet left the cursor).
	d.press(".")
	d.until("members", func() bool { return m.comp != nil && len(m.comp.shown) == 2 })
	d.press("l o tab enter")
	if l := strings.Split(m.b.ed.Text().String(), "\n")[2]; l != "snip(x.lower)" {
		t.Errorf("member: %q", l)
	}

	// A text edit replaces the word; additional edits change other lines.
	d.press("space e d")
	d.until("the menu for ed", func() bool { return m.comp != nil })
	d.press("ctrl+p enter")
	got := m.b.ed.Text().String()
	if !strings.HasSuffix(strings.TrimSuffix(got, "\n"), "snip(x.lower edited)") {
		t.Errorf("text edit: %q", got)
	}
	d.press("space i m")
	d.until("the menu for im", func() bool { return m.comp != nil })
	d.press("tab enter")
	if got := m.b.ed.Text().String(); !strings.HasPrefix(got, "import\nalpha") || !strings.HasSuffix(strings.TrimSuffix(got, "\n"), "edited imp)") {
		t.Errorf("additional edit: %q", got)
	}

	// esc closes the menu and leaves insert mode at once: Helix's popup
	// ignores esc (ignore_escape_key), so insert mode's esc runs.
	d.press("space a l")
	d.until("the menu to close", func() bool { return m.comp != nil })
	d.press("esc")
	if m.comp != nil || m.b.ed.Mode().Insert {
		t.Error("esc closes the menu and leaves insert mode")
	}
}

func TestFormatting(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one   two\nthree\nfour  five\n"})
	path := filepath.Join(dir, "a.fake")
	cfg := lsptest.Config(".fake")
	cfg.AutoFormat = true
	m, err := Open([]string{path}, Options{Servers: []hlsp.ServerConfig{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	txt := func() string { return m.b.ed.Text().String() }

	d.press(": f o r m a t enter")
	d.until("formatted", func() bool { return txt() == "one two\nthree\nfour five\n" })
	d.press("u")
	if txt() != "one   two\nthree\nfour  five\n" {
		t.Errorf("formatting is one undo step: %q", txt())
	}

	// = formats the selected lines only.
	d.press("x =")
	d.until("the first line formatted", func() bool { return txt() == "one two\nthree\nfour  five\n" })

	// :w formats first, then writes what was formatted.
	d.press(": w enter")
	d.until("written", func() bool { return !m.b.ed.Modified(m.b.saved) })
	if data, _ := os.ReadFile(path); string(data) != "one two\nthree\nfour five\n" {
		t.Errorf("on disk %q", data)
	}

	// Without a formatting server, :w writes at once.
	m.b.docs = nil
	d.press("g g i x esc : w enter")
	if data, _ := os.ReadFile(path); string(data) != "xone two\nthree\nfour five\n" {
		t.Errorf("written at once: %q", data)
	}
}

func TestSignatureHelp(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	active := func() string {
		s := m.sig.sig
		return s.Label[s.ParamFrom:s.ParamTo]
	}
	d.press("i f (")
	d.until("help", func() bool { return m.sig != nil })
	if active() != "a int" {
		t.Errorf("first parameter: %q", active())
	}
	if f := frame(m); !strings.Contains(f, "f(a int, b int)") || !strings.Contains(f, "Calls f.") || strings.Contains(f, "More.") {
		t.Errorf("drawn:\n%s", f)
	}
	d.press("1 ,")
	d.until("the second parameter", func() bool { return m.sig != nil && active() == "b int" })
	d.press("2 )")
	d.until("help closed after the call", func() bool { return m.sig == nil })
	d.press("space g (")
	d.until("help again", func() bool { return m.sig != nil })
	d.press("esc")
	if m.sig != nil {
		t.Error("leaving insert mode closes the help")
	}
}

func TestRenameAndCodeActions(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "thing bad\n", "b.fake": "use thing\n"})
	a, b := filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.fake")
	m, err := Open([]string{a, b}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 70, 14)
	d.until("both open", func() bool {
		return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open && len(m.bufs[1].docs) == 1 && m.bufs[1].docs[0].open
	})
	d.until("diagnostics", func() bool { return len(m.b.ed.Diagnostics()) == 1 })
	txt := func(b *buffer) string { return b.ed.Text().String() }

	// Rename in both files: the prompt starts with the current name.
	d.press("space r")
	d.until("the rename prompt", func() bool { _, _, open := m.b.ed.Prompt(); return open })
	if _, input, _ := m.b.ed.Prompt(); input != "thing" {
		t.Errorf("placeholder %q", input)
	}
	if got := m.promptLine(); got != "rename-to: thing" {
		t.Errorf("prompt %q", got)
	}
	d.press("ctrl+u o b j e c t enter")
	d.until("renamed", func() bool { return txt(m.bufs[1]) == "use object\n" })
	if txt(m.bufs[0]) != "object bad\n" || m.b != m.bufs[0] {
		t.Errorf("renamed in a: %q", txt(m.bufs[0]))
	}

	// Code actions on "bad": the quick fix for its diagnostic comes first.
	d.press("w w space a")
	d.until("the actions", func() bool { return m.picker != nil })
	got := m.picker.Matches()
	if len(got) != 5 || got[0] != "Replace bad with good" || got[4] != "Cannot do this (not today)" {
		t.Fatalf("actions %v", got)
	}
	d.press("enter")
	d.until("fixed", func() bool { return txt(m.b) == "object good\n" })

	// A disabled action says why.
	d.press("space a")
	d.until("the actions again", func() bool { return m.picker != nil })
	d.press("C a n n o t enter")
	if !m.isError || !strings.Contains(m.message, "not today") {
		t.Errorf("disabled: %q", m.message)
	}

	// An action resolved lazily.
	d.press("space a")
	d.until("the actions once more", func() bool { return m.picker != nil })
	d.press("h e a d e r enter")
	d.until("the header", func() bool { return strings.HasPrefix(txt(m.b), "// header\n") })

	// A command whose edit the server sends back: a new file with text.
	d.press("space a")
	d.until("the actions a last time", func() bool { return m.picker != nil })
	d.press("M a k e enter")
	made := filepath.Join(dir, "a-made.fake")
	d.until("the made file", func() bool { return m.bufferOf(made) != nil })
	if _, err := os.Stat(made); err != nil {
		t.Errorf("created on disk: %v", err)
	}
	if got := txt(m.bufferOf(made)); got != "made\n" {
		t.Errorf("made %q", got)
	}
	// It reported no work: it finished when the server answered.
	d.until("the end", func() bool { return strings.Contains(m.message, " finished in ") })
	if m.isError || len(m.commandRuns) != 0 {
		t.Errorf("message %q, runs %v", m.message, m.commandRuns)
	}
}

func TestSymbolAndDiagnosticPickers(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.fake": "func alpha\n\tvar inner\nfunc beta bad\nelsewhere\n",
		"b.fake": "func gamma meh\n",
	})
	a, b := filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.fake")
	m, err := Open([]string{a, b}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 16)
	d.until("diagnostics in both", func() bool {
		return len(m.bufs[0].ed.Diagnostics()) == 1 && len(m.bufs[1].ed.Diagnostics()) == 1 && len(m.farDiags) == 1
	})

	d.press("space s")
	// A tree: the top-level symbols, alpha's child once it is opened.
	d.until("document symbols", func() bool { return m.picker != nil && m.picker.Len() == 2 })
	d.press("right")
	if got := m.picker.Matches(); len(got) != 3 || got[0] != "alpha  function" || got[1] != "inner  variable  alpha" {
		t.Errorf("symbols %v", got)
	}
	if f := frame(m); !strings.Contains(f, "▾ alpha") || !strings.Contains(f, "    inner") {
		t.Errorf("the tree is not drawn:\n%s", f)
	}
	d.press("b e t enter")
	if r := m.b.ed.Selection().PrimaryRange(); m.b.path != a || r.From() != 27 || r.To() != 31 {
		t.Errorf("jumped to beta: %s %+v", m.b.path, r)
	}

	// Workspace symbols: the server is asked again as the query changes.
	d.press("space S")
	d.until("workspace symbols", func() bool { return m.picker != nil && m.picker.Len() == 3 })
	d.press("g a")
	d.until("the server's answer for ga", func() bool { return m.symbolQuery == "ga" && m.picker.Len() == 1 })
	if got := m.picker.Matches()[0]; !strings.HasPrefix(got, "gamma  function  fake  ") || !strings.HasSuffix(got, "b.fake") {
		t.Errorf("workspace symbol %q", got)
	}
	d.press("enter")
	if m.b.path != b || m.b.ed.Selection().PrimaryRange().From() != 5 {
		t.Errorf("jumped to gamma: %s", m.b.path)
	}

	// Diagnostics of this buffer, then of all files, open or not.
	d.press("space d")
	if got := m.picker.Matches(); len(got) != 1 || !strings.HasSuffix(got[0], "b.fake:1:12  warning  meh word") {
		t.Errorf("diagnostics %v", got)
	}
	d.press("esc space D")
	got := m.picker.Matches()
	if len(got) != 3 || !strings.Contains(got[0], "a.fake:3:11  error  bad word") ||
		!strings.Contains(got[1], "b.fake:1:12") || !strings.Contains(got[2], "elsewhere.fake:2:3  error  far away") {
		t.Fatalf("workspace diagnostics %v", got)
	}
	d.press("f a r enter")
	if !strings.HasSuffix(m.b.path, "elsewhere.fake") {
		t.Errorf("opened %s", m.b.path)
	}
}

func TestSemanticTokens(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "func run\nvar x\nconst y\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", lsptest.UTF16)}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 40, 8)
	classAt := func(p int) syntax.Class {
		for _, s := range m.b.sem.Spans {
			if s.From <= p && p < s.To {
				return s.Class
			}
		}
		return syntax.None
	}
	d.until("tokens", func() bool { return len(m.b.sem.Spans) == 6 })
	if classAt(0) != syntax.Keyword || classAt(5) != syntax.Function || classAt(13) != syntax.Variable || classAt(21) != syntax.Constant {
		t.Errorf("classes %+v", m.b.sem.Spans)
	}

	// Edits move the classes until the new answer arrives, which follows
	// the text.
	d.press("i x x esc")
	if s := m.b.sem.Spans[0]; s.From != 2 || s.To != 6 {
		t.Errorf("moved at once: %+v", s)
	}
	d.until("tokens for the new text", func() bool { return m.b.sem.Version == m.b.ed.Version() && !m.b.semBusy })
	if classAt(2) != syntax.None || classAt(11) != syntax.Keyword || classAt(15) != syntax.Variable {
		t.Errorf("xxfunc is not a keyword, var still is: %+v", m.b.sem.Spans)
	}
	// The new tokens came as changes to the last ones.
	var deltas int
	m.b.docs[0].srv.client.Call(context.Background(), "fake/deltaRequests", nil, &deltas)
	if deltas == 0 {
		t.Error("no delta was asked for")
	}

	// The server can ask for every document's tokens again.
	count := func() int {
		var n int
		if err := m.b.docs[0].srv.client.Call(context.Background(), "fake/tokenRequests", nil, &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	go m.b.docs[0].srv.client.Call(context.Background(), "fake/refresh", nil, nil)
	d.until("asked again", func() bool { return count() > before })
}

func TestServersFromConfig(t *testing.T) {
	dir := writeFiles(t, map[string]string{"x.other": "bad\n"})
	cfgDir := configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	for s <- config.servers {
		s.files[".other"] = "fake"
	}
	return config
}
`)
	m, err := Open([]string{filepath.Join(dir, "x.other")}, Options{ConfigDir: cfgDir, Config: config.Options{RegistryFS: memfs.New()},
		Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.host.Close() })
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 40, 6)
	d.until("the server for .other", func() bool { return len(m.b.ed.Diagnostics()) == 1 })
}

func TestProgressAndShowDocument(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one\n", "b.fake": "uno\ndos\n"})
	var opened []string
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")},
		OpenExternal: func(uri string) error { opened = append(opened, uri); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 50, 8)
	d.until("the document open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	c := m.b.docs[0].srv.client
	bottom := func() string {
		rows := strings.Split(strings.TrimSuffix(frame(m), "\n"), "\n")
		return rows[len(rows)-1]
	}

	go c.Call(context.Background(), "fake/progress", nil, nil)
	d.until("progress", func() bool { return strings.Contains(bottom(), "fake: Indexing a.fake 50%") })
	go c.Call(context.Background(), "fake/progressEnd", nil, nil)
	d.until("progress ended", func() bool { return !strings.Contains(bottom(), "Indexing") })

	// A file to show, with a selection.
	b := filepath.Join(dir, "b.fake")
	shown := make(chan bool, 1)
	go func() {
		var ok bool
		c.Call(context.Background(), "fake/showDocument", map[string]any{"uri": hlsp.URI(b), "takeFocus": true,
			"selection": map[string]any{"start": map[string]any{"line": 1, "character": 0}, "end": map[string]any{"line": 1, "character": 3}}}, &ok)
		shown <- ok
	}()
	d.until("b shown", func() bool { return m.b.path == b })
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 4 || r.To() != 7 {
		t.Errorf("selection %+v", r)
	}
	if !<-shown {
		t.Error("the server is told it was shown")
	}

	// Web pages go to the opener; other external URIs are refused.
	go c.Call(context.Background(), "fake/showDocument", map[string]any{"uri": "https://example.com/doc", "external": true}, nil)
	d.until("opened", func() bool { return len(opened) == 1 })
	refused := make(chan bool, 1)
	go func() {
		var ok bool
		c.Call(context.Background(), "fake/showDocument", map[string]any{"uri": "file:///bin/sh", "external": true}, &ok)
		refused <- ok
	}()
	d.until("the answer", func() bool { return len(refused) == 1 })
	if <-refused || len(opened) != 1 {
		t.Errorf("a file is not opened externally: %v", opened)
	}
}

func TestInlayHints(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x := 1\ncall(y)\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 40, 6)
	row := func(i int) string {
		return strings.TrimRight(strings.Split(frame(m), "\n")[i], " ")
	}
	d.until("hints", func() bool {
		return strings.HasSuffix(row(0), "█: int := 1") && strings.HasSuffix(row(1), "call(n: y)")
	})

	// Hints move with edits before new ones arrive, and the cursor stays on
	// the text.
	d.press("i z z")
	if !strings.Contains(row(0), "zz█: int := 1") { // the cursor is on the x
		t.Errorf("moved hint: %q", row(0))
	}
	d.until("hints after the edit", func() bool { return m.b.hints.version == m.b.ed.Version() && !m.b.hintsBusy })
	d.press("esc")

	// The server asks for new hints.
	go m.b.docs[0].srv.client.Call(context.Background(), "fake/hintRefresh", nil, nil)
	d.until("refreshed hints", func() bool { return strings.Contains(row(0), "zz█: num := 1") })

	d.press(": i n l a y - h i n t s space o f f enter")
	if strings.Contains(row(0), "num") || !strings.HasSuffix(row(1), "call(y)") {
		t.Errorf("hints off: %q %q", row(0), row(1))
	}
	d.press(": i n l a y - h i n t s enter")
	d.until("hints on again", func() bool { return strings.Contains(row(0), "zz█: num := 1") })
}

func TestHintsScroll(t *testing.T) {
	// Each "call(" gets a three column hint "n: ", so the end of the line
	// is 15 columns further right than its text.
	line := strings.Repeat("call(", 5) + "end"
	dir := writeFiles(t, map[string]string{"a.fake": line + "\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 30, 5) // 25 columns of text after the gutter
	d.until("hints", func() bool { return len(m.b.hints.list) == 5 })
	d.press("g l") // the last character, "d", at text column 27, drawn at 42
	if !strings.Contains(frame(m), "█") {
		t.Errorf("the cursor is off screen, left %d:\n%s", m.win.left, frame(m))
	}
}

func TestCompletionResolve(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "beta\n\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 16)
	d.until("the document open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	selectLabel := func(label string) {
		t.Helper()
		for n, i := range m.comp.shown {
			if m.comp.items[i].Label == label {
				m.comp.selected = n
				return
			}
		}
		t.Fatalf("%s is not shown", label)
	}

	// Selecting an item asks for its documentation, shown beside the menu.
	// "edit" has no data of its own and resolves with the list's.
	d.press("j i e d")
	d.until("the menu", func() bool { return m.comp != nil })
	selectLabel("edit")
	m.comp.selected--
	d.press("tab")
	d.until("the documentation", func() bool { return strings.Contains(frame(m), "Docs for edit (defaults).") })
	if !strings.Contains(frame(m), "a text edit") {
		t.Errorf("the detail is shown too:\n%s", frame(m))
	}
	d.press("esc esc u")

	// An item inserted before it was resolved gets its additional edits
	// once the answer arrives.
	d.press("i l a")
	d.until("the menu", func() bool { return m.comp != nil })
	selectLabel("lazy")
	d.press("enter")
	d.until("the additional edit", func() bool { return m.b.ed.Text().String() == "lazy import\nbeta\nlazy\n" })
}

func TestSnippetTabstops(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	line := func() string { return strings.Split(m.b.ed.Text().String(), "\n")[0] }
	selected := func() []string {
		var out []string
		t := m.b.ed.Text()
		for _, r := range m.b.ed.Selection().Ranges {
			out = append(out, t.Slice(r.From(), r.To()))
		}
		return out
	}

	d.press("i l o o")
	d.until("the menu", func() bool {
		return m.comp != nil && len(m.comp.shown) > 0 && m.comp.items[m.comp.shown[0]].Label == "loop"
	})
	d.press("tab enter")
	if line() != "for i in list { i }" || fmt.Sprint(selected()) != "[i i]" {
		t.Fatalf("inserted %q, selected %q", line(), selected())
	}
	// Typing replaces the placeholder in both places.
	d.press("k")
	if line() != "for k in list { k }" {
		t.Errorf("mirrored: %q", line())
	}
	// tab selects the next stop; backspace deletes it.
	d.press("tab")
	if fmt.Sprint(selected()) != "[list]" {
		t.Errorf("second stop: %q", selected())
	}
	d.press("backspace x s")
	if line() != "for k in xs { k }" {
		t.Errorf("replaced: %q", line())
	}
	// shift+tab goes back, with what was typed.
	d.press("shift+tab")
	if fmt.Sprint(selected()) != "[k k]" {
		t.Errorf("back: %q", selected())
	}
	// The last stop ends the session, after the snippet.
	d.press("tab tab")
	if m.snip != nil {
		t.Error("the session ends at $0")
	}
	d.press("e n d")
	if line() != "for k in xs { k }end" {
		t.Errorf("after the snippet: %q", line())
	}
}

func TestSelectReferences(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one two one\n+ none one\n", "b.fake": "one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("both documents open", func() bool {
		return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open && len(m.bufs[1].docs) == 1 && m.bufs[1].docs[0].open
	})
	d.press("w w w") // the second "one"
	d.press("space h")
	d.until("the uses selected", func() bool { return len(m.b.ed.Selection().Ranges) > 1 || m.message != "" })
	sel := m.b.ed.Selection()
	var got []string
	for _, r := range sel.Ranges {
		got = append(got, fmt.Sprintf("%d-%d", r.From(), r.To()))
	}
	// Whole words in this document only; "none" is not a use.
	if strings.Join(got, " ") != "0-3 8-11 19-22" || sel.Primary != 1 {
		t.Errorf("selected %v, primary %d", got, sel.Primary)
	}

	d.press(", j g h space h") // on the "+"
	d.until("the message", func() bool { return m.message != "" })
	if m.message != "No references found." {
		t.Errorf("message %q", m.message)
	}
}

func TestExpandSelection(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "alpha beta\ngamma\n", "b.txt": "f(x, y)\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.txt")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	selected := func() string {
		r := m.b.ed.Selection().PrimaryRange()
		return m.b.ed.Text().Slice(r.From(), r.To())
	}
	// With the server: the word, the line, the document.
	d.press("w l")
	for _, want := range []string{"beta", "alpha beta", "alpha beta\ngamma\n"} {
		d.press("alt+o")
		d.until(want, func() bool { return selected() == want })
	}
	d.press("alt+i alt+i")
	if selected() != "beta" {
		t.Errorf("shrunk to %q", selected())
	}

	// Without one: brackets.
	d.press("g n")
	if m.b.path != filepath.Join(dir, "b.txt") {
		t.Fatalf("buffer %q", m.b.path)
	}
	d.press("f x ; alt+o")
	if selected() != "x, y" {
		t.Errorf("inside the parentheses: %q", selected())
	}
	d.press("alt+o")
	if selected() != "(x, y)" {
		t.Errorf("around: %q", selected())
	}
}

func TestFunctionObjects(t *testing.T) {
	src := "func a() {\n\tone\n}\n\nfunc b() {\n\ttwo\n}\n"
	dir := writeFiles(t, map[string]string{"a.fake": src})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the symbols", func() bool { return len(m.b.ed.Symbols()) == 2 })
	selected := func() string {
		r := m.b.ed.Selection().PrimaryRange()
		return m.b.ed.Text().Slice(r.From(), r.To())
	}
	d.press("] f")
	if selected() != "func b() {\n\ttwo\n}" {
		t.Errorf("] f: %q", selected())
	}
	d.press("m i f")
	if selected() != "\n\ttwo\n" {
		t.Errorf("m i f: %q", selected())
	}
	// New symbols arrive after an edit.
	d.press("g g O f u n c space z space { enter } esc")
	d.until("three functions", func() bool { return len(m.b.ed.Symbols()) == 3 })
}

func TestSaveNotifications(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one TODO\n", "slow.fake": "slow TODO\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "slow.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("both open", func() bool {
		return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open && len(m.bufs[1].docs) == 1 && m.bufs[1].docs[0].open
	})
	saves := func() []string {
		var out []string
		if err := m.bufs[0].docs[0].srv.client.Call(context.Background(), "fake/saves", nil, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// The server's edits are made before writing, in order with the
	// notifications.
	d.press(": w enter")
	d.until("written", func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "a.fake"))
		return string(data) == "one DONE\n"
	})
	d.until("didSave", func() bool { return len(saves()) == 3 })
	if got := strings.Join(saves(), " | "); got != "willSave Manual one TODO\n | willSaveWaitUntil | didSave" {
		t.Errorf("saves %q", got)
	}

	// A slow server does not keep the file from being written: after a
	// second it is written without the server's edits.
	d.press("g n i x esc")
	start := time.Now()
	d.press(": w enter")
	d.until("the slow one written", func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "slow.fake"))
		return string(data) == "xslow TODO\n"
	})
	if took := time.Since(start); took < saveWait/2 || took > 2*time.Second {
		t.Errorf("writing took %v", took)
	}
	// The message says the file was written, and why without the edits.
	if !m.isError || !strings.Contains(m.message, `"slow.fake" written`) || !strings.Contains(m.message, "before saving:") {
		t.Errorf("message %q (error %v)", m.message, m.isError)
	}
}

func TestPullDiagnostics(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one bad\nelsewhere\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_PULL=1")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	message := func() string {
		ds := m.b.ed.Diagnostics()
		if len(ds) != 1 {
			return fmt.Sprint(len(ds), " diagnostics")
		}
		return ds[0].Message
	}
	d.until("pulled diagnostics", func() bool { return message() == "bad word" })
	// Related documents count as reports for files not open.
	if far := m.farDiags; len(far) != 1 {
		t.Errorf("far diagnostics %v", far)
	}
	c := m.b.docs[0].srv.client
	pulls := func() int {
		var n int
		c.Call(context.Background(), "fake/pulls", nil, &n)
		return n
	}

	// An edit pulls again, and the diagnostic follows.
	d.press("g g i x esc")
	d.until("the moved diagnostic", func() bool {
		ds := m.b.ed.Diagnostics()
		return len(ds) == 1 && ds[0].From == 5 && pulls() >= 2
	})

	// A refresh pulls again without an edit.
	before := pulls()
	go c.Call(context.Background(), "fake/diagRefresh", nil, nil)
	d.until("refreshed", func() bool { return message() == "bad again" })
	if pulls() != before+1 {
		t.Errorf("pulls %d after %d", pulls(), before)
	}
}

func TestMoveFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "use util\n", "util.fake": "func util\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "util.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("both open", func() bool {
		return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open && len(m.bufs[1].docs) == 1 && m.bufs[1].docs[0].open
	})
	c := m.bufs[0].docs[0].srv.client
	ops := func() string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		return strings.Join(out, " | ")
	}

	// :move asks the server first; its edits fix the other file.
	d.press("g n : m o v e space " + strings.Join(strings.Split(filepath.Join(dir, "lib.fake"), ""), " ") + " enter")
	d.until("moved", func() bool { return strings.HasPrefix(m.message, "moved to") })
	if got := m.bufs[0].ed.Text().String(); got != "use lib\n" {
		t.Errorf("the import: %q", got)
	}
	if m.b.path != filepath.Join(dir, "lib.fake") {
		t.Errorf("the buffer follows: %q", m.b.path)
	}
	if _, err := os.Stat(filepath.Join(dir, "util.fake")); err == nil {
		t.Error("the old file is gone")
	}
	d.until("didRename", func() bool { return strings.Contains(ops(), "didRenameFiles util.fake lib.fake") })
	if !strings.HasPrefix(ops(), "willRename util.fake lib.fake") {
		t.Errorf("ops %q", ops())
	}
	// Moving onto an existing file is refused.
	d.press(": m v space " + strings.Join(strings.Split(filepath.Join(dir, "a.fake"), ""), " ") + " enter")
	if !strings.HasSuffix(m.message, "exists") {
		t.Errorf("message %q", m.message)
	}

	// Writing a new file tells the server it was created.
	d.press(": w space " + strings.Join(strings.Split(filepath.Join(dir, "new.fake"), ""), " ") + " enter")
	d.until("didCreate", func() bool { return strings.Contains(ops(), "didCreateFiles new.fake") })
}

func TestWatchedFiles(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one\n", "x.cfg": "k\n", "sub/y.cfg": "k\n", "notes.txt": "n\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	c := m.b.docs[0].srv.client
	ops := func() []string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		var watched []string
		for _, o := range out {
			if strings.HasPrefix(o, "watched") {
				watched = append(watched, o)
			}
		}
		return watched
	}
	write := func(name string) {
		t.Helper()
		d.press(": w ! space " + strings.Join(strings.Split(filepath.Join(dir, name), ""), " ") + " enter")
		d.until("written "+name, func() bool { return strings.HasPrefix(m.message, fmt.Sprintf("%q written", filepath.Base(name))) })
		m.message = ""
	}

	// Nothing is sent before the server registers watchers.
	write("a.fake")
	if err := c.Call(context.Background(), "fake/watch", hlsp.URI(dir), nil); err != nil {
		t.Fatal(err)
	}
	write("a.fake")    // changed: *.fake
	write("b.fake")    // created: *.fake
	write("x.cfg")     // changed: *.cfg below the folder
	write("sub/y.cfg") // a bare relative pattern matches in subfolders
	write("z.cfg")     // created: the *.cfg watcher wants changes only
	write("notes.txt") // not watched
	want := "watched Changed a.fake | watched Created b.fake | watched Changed x.cfg | watched Changed y.cfg"
	d.until(want, func() bool { return strings.Join(ops(), " | ") == want })

	c.Call(context.Background(), "fake/unwatch", nil, nil)
	write("a.fake")
	if got := strings.Join(ops(), " | "); got != want {
		t.Errorf("after unregistering: %s", got)
	}
}

func TestGotoFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.txt":     "read sub/b.txt or b.txt:2:3 now\n",
		"sub/b.txt": "one\ntwo\nthree\n",
		"b.txt":     "first\nsecond line\n",
		"m.fake":    "import \"sub/b.txt\" see:z\n",
		"z.fake":    "z1\nz2 here\n",
	})
	var opened []string
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")},
		OpenExternal: func(u string) error { opened = append(opened, u); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	cursor := func() (int, int) {
		t := m.b.ed.Text()
		c := m.b.ed.Selection().PrimaryRange().Cursor(t)
		l := t.ByteToLine(c)
		return l + 1, c - t.LineStart(l) + 1
	}

	// The path under the cursor, relative to the file.
	d.press("w w ; g f")
	if filepath.Base(m.b.path) != "b.txt" || filepath.Base(filepath.Dir(m.b.path)) != "sub" {
		t.Fatalf("opened %q (%s)", m.b.path, m.message)
	}
	// A selection's text, with :line:col.
	d.press("ctrl+o")
	if filepath.Base(m.b.path) != "a.txt" {
		t.Fatalf("back in %q", m.b.path)
	}
	d.press("g g 1 8 l v 8 l g f")
	if l, c := cursor(); m.b.path != filepath.Join(dir, "b.txt") || l != 2 || c != 3 {
		t.Errorf("at %s %d:%d (%s)", m.b.path, l, c, m.message)
	}
	// A URL goes to the system's opener.
	m.b.ed.Commit()
	d.press("g g O h t t p s : / / x . o r g / a esc h g f")
	if strings.Join(opened, " ") != "https://x.org/a" {
		t.Errorf("opened %v", opened)
	}

	// Document links win: the server links the quoted path and resolves
	// see:z to z.fake#L2,3.
	d.press(": o space " + strings.Join(strings.Split(filepath.Join(dir, "m.fake"), ""), " ") + " enter")
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	d.press("g g 9 l g f")
	d.until("the link", func() bool { return strings.HasSuffix(m.b.path, filepath.Join("sub", "b.txt")) })
	d.press("ctrl+o g l b g f")
	d.until("the resolved link", func() bool { return filepath.Base(m.b.path) == "z.fake" })
	if l, c := cursor(); l != 2 || c != 3 {
		t.Errorf("at %d:%d", l, c)
	}
}

func TestCodeLens(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "intro\nfunc one\nbody\nfunc two\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("lenses", func() bool { return len(m.b.lenses.list) == 4 })
	if f := frame(m); !strings.Contains(f, "func one  run one | refs") || !strings.Contains(f, "func two  run two | refs") {
		t.Errorf("frame:\n%s", f)
	}
	c := m.b.docs[0].srv.client
	ops := func() string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		return strings.Join(out, " | ")
	}

	// No lens on the line.
	d.press("g g : " + keysOfText("code-lens") + " enter")
	if m.message != "No code lenses on this line." {
		t.Errorf("message %q", m.message)
	}
	// One lens that runs something (refs only shows a count): it runs.
	d.press("j : " + keysOfText("code-lens") + " enter")
	d.until("ran", func() bool { return ops() == "ran one" })
	// The work goes on after the server answered; the status line says
	// when it ended, with what it said last.
	d.until("the end", func() bool { return strings.HasPrefix(m.message, "run one finished in ") })
	if !strings.HasSuffix(m.message, ": Running tests: ok  one") || len(m.commandRuns) != 0 {
		t.Errorf("message %q, runs %v", m.message, m.commandRuns)
	}
	// What the server tells the user while it runs is its result.
	d.press("j j : " + keysOfText("code-lens") + " enter")
	d.until("the second end", func() bool { return strings.HasPrefix(m.message, "run two finished in ") })
	if !strings.HasSuffix(m.message, ": all tests passed") || m.isError {
		t.Errorf("message %q", m.message)
	}
	// Failed tests, as gopls's: the result, the output in a popup.
	d.run(m.executeCommand(c, hlsp.Command{Title: "run three", Command: "fake.run", Arguments: []json.RawMessage{json.RawMessage(`"three"`)}}))
	d.until("the failure", func() bool { return strings.HasPrefix(m.message, "run three failed after ") })
	if !strings.HasSuffix(m.message, ": 1 / 2 tests failed") || !m.isError || !strings.Contains(m.hover, "--- FAIL: three") || len(m.commandRuns) != 0 {
		t.Errorf("message %q, hover %q, runs %v", m.message, m.hover, m.commandRuns)
	}
	m.hover = ""
	// A result told after the command finished, as zirric lsp's.
	d.run(m.executeCommand(c, hlsp.Command{Title: "run four", Command: "fake.run", Arguments: []json.RawMessage{json.RawMessage(`"four"`)}}))
	d.until("the late result", func() bool {
		return strings.HasPrefix(m.message, "run four finished in ") && strings.HasSuffix(m.message, ": Tests: 3 passed.")
	})
	if m.isError {
		t.Errorf("message %q", m.message)
	}
	d.press("k k")

	// Lenses follow edits, and the server is asked again.
	d.press("g g O n e w esc")
	d.until("moved lenses", func() bool {
		f := frame(m)
		return strings.Contains(f, "func one  run one") && m.b.lensAsked == m.b.ed.Version() && !m.b.lensBusy
	})
	if l := m.b.lenses.list[0]; m.b.ed.Text().Slice(l.at, l.at+8) != "func one" {
		t.Errorf("lens at %d", l.at)
	}
}

func TestHierarchy(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.fake": "func main\n  helper()\n  other()\nfunc helper\n  other()\nfunc other\n  done\n",
		"t.fake": "type Base\ntype Mid: Base\ntype Leaf: Mid\n",
	})
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "t.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 14)
	d.until("open", func() bool {
		return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open && len(m.bufs[1].docs) == 1 && m.bufs[1].docs[0].open
	})
	labels := func() []string {
		if m.picker == nil {
			return []string{"message: " + m.message}
		}
		var out []string
		for _, label := range m.picker.Matches() {
			f := strings.Fields(label)
			out = append(out, f[0]+"@"+filepath.Base(f[len(f)-1]))
		}
		return out
	}
	command := func(c string) {
		t.Helper()
		m.picker, m.message = nil, ""
		d.press(": " + strings.Join(strings.Split(c, ""), " ") + " enter")
		d.until(c, func() bool { return m.picker != nil || m.message != "" })
	}

	// Callers of other: main and helper, at their calls.
	d.press("/ ^ f u n c space o enter ;")
	command("incoming-calls")
	if m.picker == nil {
		t.Fatalf("no picker: %q", m.message)
	}
	if got := strings.Join(labels(), " "); got != "main@a.fake:3:3 helper@a.fake:5:3" && got != "helper@a.fake:5:3 main@a.fake:3:3" {
		t.Errorf("incoming %s", got)
	}
	// Opening helper asks for its callers: main, one level deeper.
	m.picker.SetQuery("")
	m.picker.Reselect(func(it picker.Item) bool { return strings.HasPrefix(it.Label, "helper") })
	d.press("right")
	d.until("helper's callers", func() bool { return m.picker.Len() == 3 })
	if f := frame(m); !strings.Contains(f, "▾ helper") || !strings.Contains(f, "  ▸ main") {
		t.Errorf("the tree is not drawn:\n%s", f)
	}
	// What main calls, at their names; choosing one jumps there.
	d.press("esc g g e e")
	command("outgoing-calls")
	if got := strings.Join(labels(), " "); got != "helper@a.fake:4:6 other@a.fake:6:6" {
		t.Errorf("outgoing %s", got)
	}
	d.press("enter")
	if l := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text())); l != 3 {
		t.Errorf("jumped to line %d", l+1)
	}
	// other calls nothing.
	d.press("6 g g e e")
	command("outgoing-calls")
	if m.message != "No outgoing calls of other." {
		t.Errorf("message %q", m.message)
	}

	// Types.
	d.press("g n g g j e e")
	command("supertypes")
	if got := strings.Join(labels(), " "); got != "Base@t.fake:1:6" {
		t.Errorf("supertypes %s", got)
	}
	d.press("esc")
	command("subtypes")
	if got := strings.Join(labels(), " "); got != "Leaf@t.fake:3:6" {
		t.Errorf("subtypes %s", got)
	}
}

func TestLinkedEditing(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "<div>text</div>\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	text := func() string { return m.b.ed.Text().String() }

	// Typing into the opening name renames the closing one.
	d.press("g g l l l a")
	d.until("linked ranges", func() bool { return m.linked != nil })
	d.press("x")
	if got := text(); got != "<divx>text</divx>\n" {
		t.Errorf("after typing %q", got)
	}
	d.press("backspace backspace")
	if got := text(); got != "<di>text</di>\n" {
		t.Errorf("after deleting %q", got)
	}
	// One undo step takes all of it back.
	d.press("esc u")
	if got := text(); got != "<div>text</div>\n" {
		t.Errorf("after undo %q", got)
	}
	if m.linked != nil {
		t.Error("normal mode ends linked editing")
	}

	// Text that breaks the pattern ends it.
	d.press("g g l l l a")
	d.until("linked ranges", func() bool { return m.linked != nil })
	d.press("space y")
	if got := text(); got != "<div y>text</div>\n" || m.linked != nil {
		t.Errorf("after a space %q, linked %v", got, m.linked != nil)
	}
	d.press("esc")

	// Outside a tag nothing is linked.
	d.press("g g 7 l i z")
	if got := text(); got != "<div y>ztext</div>\n" {
		t.Errorf("plain typing %q", got)
	}
}

func TestFormatOnType(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	m.shared.AutoPairs = false // the braces typed here are the server's to format
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	text := func() string { return m.b.ed.Text().String() }

	// ";" trims the spaces before it.
	d.press("g g A space space ;")
	d.until("trimmed", func() bool { return text() == "x;\n" })
	// A new line after "{" is indented.
	d.press("space { enter")
	d.until("indented", func() bool { return text() == "x; {\n\t\n" })
	d.press("y esc")
	if got := text(); got != "x; {\n\ty\n" {
		t.Errorf("text %q", got)
	}
	// Other characters do not ask; one undo takes back the formatting too.
	var ops []string
	m.b.docs[0].srv.client.Call(context.Background(), "fake/fileOps", nil, &ops)
	if strings.Join(ops, " ") != `onType ";" onType "\n"` {
		t.Errorf("requests %v", ops)
	}
	d.press("u")
	if got := text(); got != "x\n" {
		t.Errorf("after undo %q", got)
	}
}

func TestColorSwatches(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "fg: #ff8000;\nbg: #nothex\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("swatches", func() bool { return len(m.b.swatches.list) == 1 })
	if s := m.b.swatches.list[0]; s.at != 4 || s.color != "#ff8000" {
		t.Errorf("swatch %+v", s)
	}
	if f := frame(m); !strings.Contains(f, "g: ■ #ff8000;") {
		t.Errorf("frame:\n%s", f)
	}
	// Swatches follow edits and count for the cursor's column on screen.
	d.press("g g i x x esc")
	if s := m.b.swatches.list[0]; s.at != 6 {
		t.Errorf("moved swatch at %d", s.at)
	}
	if w := m.hintWidth(m.b, 0, 10); w != 2 {
		t.Errorf("width before the color %d", w)
	}
	if hexColor(lsp.Color{Red: 1, Green: 0.5, Blue: 2}) != "#ff80ff" {
		t.Error("hexColor")
	}
}

func TestCommitCharacters(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "alpha alpine\n\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	m.shared.AutoPairs = false // "(" commits here, without its pair
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 16)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	line := func() string { return strings.Split(m.b.ed.Text().String(), "\n")[1] }
	menu := func(keys string) {
		t.Helper()
		d.press(keys)
		d.until("the menu", func() bool { return m.comp != nil && len(m.comp.shown) > 0 })
	}

	// Without a picked item, a commit character is only typed.
	menu("j i a l")
	d.press(".")
	if line() != "al." {
		t.Errorf("unpicked: %q", line())
	}
	d.press("esc esc")

	// A picked item is accepted by the list's commit characters.
	menu("o a l p")
	d.press("tab .")
	if got := strings.Split(m.b.ed.Text().String(), "\n")[2]; got != "alpha." || m.comp != nil {
		t.Errorf("committed with .: %q", got)
	}
	d.press("esc esc")

	// An item's own characters replace the list's: invoke takes "(" and
	// not ";".
	menu("o i n v")
	d.press("tab ;")
	if got := strings.Split(m.b.ed.Text().String(), "\n")[3]; got != "inv;" {
		t.Errorf("; is not invoke's: %q", got)
	}
	d.press("esc esc")
	menu("o i n v")
	d.press("tab (")
	if got := strings.Split(m.b.ed.Text().String(), "\n")[4]; got != "invoke(" {
		t.Errorf("committed with (: %q", got)
	}
}

func TestWorkspaceDiagnostics(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one bad\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_PULL=1")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 14)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })

	// The picker asks the server about the whole workspace; the file that
	// is not open shows up.
	d.press("space D")
	if m.picker == nil {
		t.Fatal("no picker")
	}
	d.until("the workspace report", func() bool {
		return !m.picker.Loading && strings.Contains(strings.Join(m.picker.Matches(), "\n"), "unopened problem")
	})
	if got := strings.Join(m.picker.Matches(), "\n"); !strings.Contains(got, "a.fake:1:5") || !strings.Contains(got, "unopened.fake:3:1") {
		t.Errorf("matches:\n%s", got)
	}
	// Asking again sends the result ids: the unopened file's report is
	// unchanged and stays.
	d.press("esc space D")
	c := m.b.docs[0].srv.client
	d.until("asked twice", func() bool {
		var n int
		c.Call(context.Background(), "fake/wsPulls", nil, &n)
		return n == 2 && !m.picker.Loading
	})
	if got := strings.Join(m.picker.Matches(), "\n"); !strings.Contains(got, "unopened problem") {
		t.Errorf("after an unchanged report:\n%s", got)
	}
	if m.wsResults[c][hlsp.URI(filepath.Join(dir, "unopened.fake"))] != "u1" {
		t.Errorf("result ids %v", m.wsResults[c])
	}
}

func TestCreateAndDeleteFiles(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "main\n"})
	n := filepath.Join(dir, "n.fake")
	m, err := Open([]string{filepath.Join(dir, "a.fake"), n}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	c := m.bufs[0].docs[0].srv.client
	ops := func() string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		return strings.Join(out, " | ")
	}

	// A buffer whose file is not on disk yet cannot be deleted.
	d.press("g n : r m enter")
	if !m.isError || !strings.Contains(m.message, "not on disk") {
		t.Errorf("message %q", m.message)
	}

	// Writing a new file lets the server edit the others first.
	d.press("i x esc : w enter")
	d.until("written", func() bool { return strings.Contains(m.message, "written") })
	if got := m.bufs[0].ed.Text().String(); got != "uses n\nmain\n" {
		t.Errorf("the other file: %q", got)
	}
	if b, _ := os.ReadFile(n); string(b) != "x" {
		t.Errorf("n.fake: %q", b)
	}
	d.until("didCreate", func() bool { return strings.Contains(ops(), "didCreateFiles n.fake") })
	if !strings.HasPrefix(ops(), "willCreate n.fake") {
		t.Errorf("ops %q", ops())
	}
	// Writing it again creates nothing.
	d.press("i y esc : w enter")
	d.until("written again", func() bool { b, _ := os.ReadFile(n); return string(b) == "xy" })
	if strings.Count(ops(), "willCreate") != 1 {
		t.Errorf("ops %q", ops())
	}

	// Unsaved changes keep the file.
	d.press("i z esc : d e l e t e enter")
	if !m.isError || !strings.Contains(m.message, ":delete!") {
		t.Errorf("message %q", m.message)
	}
	// :delete! lets the server edit the others, deletes the file and
	// closes its buffer.
	d.press(": d e l e t e ! enter")
	d.until("deleted", func() bool { return strings.HasPrefix(m.message, "deleted") })
	if _, err := os.Stat(n); err == nil {
		t.Error("n.fake is still there")
	}
	if len(m.bufs) != 1 || m.b != m.bufs[0] {
		t.Errorf("%d buffers", len(m.bufs))
	}
	if got := m.bufs[0].ed.Text().String(); got != "main\n" {
		t.Errorf("after the delete: %q", got)
	}
	d.until("didDelete", func() bool { return strings.Contains(ops(), "didDeleteFiles n.fake") })
	if !strings.Contains(ops(), "willDelete n.fake") {
		t.Errorf("ops %q", ops())
	}
}

func TestServerQuestions(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	c := m.b.docs[0].srv.client
	answers := func() string {
		var out []string
		c.Call(context.Background(), "fake/answers", nil, &out)
		return strings.Join(out, " | ")
	}

	// A question shows its actions in a picker; choosing one answers.
	go c.Call(context.Background(), "fake/ask", "Reload?", nil)
	d.until("the question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	if got := m.picker.Matches(); strings.Join(got, ",") != "Yes,No" || !strings.Contains(frame(m), "Reload?") {
		t.Errorf("actions %v\n%s", got, frame(m))
	}
	d.press("down enter")
	d.until("answered", func() bool { return answers() == "Reload?: No" })

	// A question waits for an open picker to close; esc answers with
	// none.
	d.press("space b")
	go c.Call(context.Background(), "fake/ask", "First?", nil)
	d.until("queued", func() bool { return len(m.asks) == 1 })
	if m.pickerKind != "buffers" {
		t.Errorf("the question replaced the %s picker", m.pickerKind)
	}
	d.press("esc")
	if m.picker == nil || m.pickerKind != "ask" || !strings.Contains(m.message, "First?") {
		t.Fatalf("the question after the picker: %q", m.message)
	}
	d.press("esc")
	d.until("answered with none", func() bool { return strings.Count(answers(), "|") == 1 })
	go c.Call(context.Background(), "fake/ask", "Second?", nil)
	d.until("the second", func() bool { return m.picker != nil && strings.Contains(m.message, "Second?") })
	d.press("enter")
	d.until("both answered", func() bool { return strings.Count(answers(), "|") == 2 })
	if got := answers(); got != "Reload?: No | First?: none | Second?: Yes" {
		t.Errorf("answers %q", got)
	}
	if m.picker != nil {
		t.Error("the picker stays open")
	}
}

func TestRangesFormatting(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "one   two\nthree\nfour  five\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	c := m.b.docs[0].srv.client
	ops := func() string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		return strings.Join(out, " | ")
	}
	// Two selections go to the server in one rangesFormatting request.
	d.press("x C =")
	d.until("formatted", func() bool { return strings.HasPrefix(m.b.ed.Text().String(), "one two\nthree") })
	if got := ops(); !strings.Contains(got, "rangesFormatting 2") {
		t.Errorf("requests: %q", got)
	}
}

func TestSettingsPushedOnReload(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n"})
	cfgDir := configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	for s <- config.servers {
		s.settings["level"] = 1
	}
	return config
}
`)
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")},
		ConfigDir: cfgDir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.host.Close() })
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	c := m.b.docs[0].srv.client
	ops := func() string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		return strings.Join(out, " | ")
	}
	// Reloading the same config sends nothing.
	d.press(": c o n f i g - r e l o a d enter")
	if got := ops(); strings.Contains(got, "didChangeConfiguration") {
		t.Errorf("unchanged settings were sent: %q", got)
	}
	os.WriteFile(filepath.Join(cfgDir, "config.zirr"), []byte("mod user.config\n\nimport hang\nimport strings\n\n"+`
fn configure(config: hang.Config) -> hang.Config {
	for s <- config.servers {
		s.settings["level"] = 2
	}
	return config
}
`), 0o644)
	d.press(": c o n f i g - r e l o a d enter")
	d.until("the new settings sent", func() bool { return strings.Contains(ops(), `didChangeConfiguration {"level":2}`) })
	if got := c.Config.Section("level"); got != float64(2) && got != int64(2) && got != 2 {
		t.Errorf("workspace/configuration would answer %v (%T)", got, got)
	}
}

func TestWorkspaceSymbolResolve(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n", "b.fake": "\n\nfunc lazyOne\n"})
	a, b := filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.fake")
	m, err := Open([]string{a, b}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 16)
	d.until("both open", func() bool {
		return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open && len(m.bufs[1].docs) == 1 && m.bufs[1].docs[0].open
	})
	c := m.bufs[0].docs[0].srv.client
	ops := func() string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		return strings.Join(out, " | ")
	}
	d.press("space S")
	d.until("the lazy symbol listed", func() bool { return m.picker != nil && m.picker.Len() == 1 })
	if got := ops(); strings.Contains(got, "resolved") {
		t.Errorf("resolved before choosing: %q", got)
	}
	d.press("enter")
	d.until("jumped into b.fake", func() bool { return m.b.path == b })
	if got := m.b.ed.Selection().PrimaryRange().From(); got != 7 {
		t.Errorf("cursor at %d, want the name on line 3 (7)", got)
	}
	if got := ops(); !strings.Contains(got, "resolved lazyOne") {
		t.Errorf("not resolved: %q", got)
	}
}

func TestColorPresentation(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "c = #ff8000\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	txt := func() string { return m.b.ed.Text().String() }

	// Outside a color there is nothing to choose.
	d.press(": " + keysOfText("color-presentation") + " enter")
	d.until("the failure", func() bool { return strings.Contains(m.message, "no color at the cursor") })

	d.press("f #")
	d.press(": " + keysOfText("color-presentation") + " enter")
	d.until("the picker", func() bool { return m.picker != nil && m.pickerKind == "color_presentations" && m.picker.Len() == 2 })
	if got := m.picker.Matches(); got[0] != "rgb(255, 128, 0)" || got[1] != "#FF8000" {
		t.Errorf("presentations %v", got)
	}
	d.press("enter")
	if txt() != "c = rgb(255, 128, 0)\n" {
		t.Errorf("with the edit: %q", txt())
	}
	d.press("u")
	if txt() != "c = #ff8000\n" {
		t.Errorf("one undo step: %q", txt())
	}
	// A presentation without an edit writes its label over the color.
	d.press(": " + keysOfText("color-presentation") + " enter")
	d.until("the picker again", func() bool { return m.picker != nil && m.picker.Len() == 2 })
	d.press("down enter")
	if txt() != "c = #FF8000\n" {
		t.Errorf("with the label: %q", txt())
	}
}

func TestProvidedDocument(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "use external\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	c := m.b.docs[0].srv.client

	// gd into a document the server provides: a buffer named by its URI.
	d.press("w w g d")
	d.until("the provided document", func() bool { return m.b.uri == "fake:lib/external" })
	if got := m.b.ed.Text().String(); got != "// version 0\nfunc external\n" {
		t.Errorf("text %q", got)
	}
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 18 || r.To() != 26 {
		t.Errorf("selected %+v, want external on line 2", r)
	}
	if m.b.path != "" || m.b.name() != "fake:lib/external" {
		t.Errorf("path %q name %q", m.b.path, m.b.name())
	}
	// :w refuses; a second gd reuses the buffer.
	d.press(": w enter")
	if !strings.Contains(m.message, "provides this document") {
		t.Errorf("write: %q", m.message)
	}
	n := len(m.bufs)
	d.press("ctrl+o g g w w g d")
	d.until("back in it", func() bool { return m.b.uri == "fake:lib/external" })
	if len(m.bufs) != n {
		t.Errorf("%d buffers, want %d", len(m.bufs), n)
	}
	// The server says it changed: the unmodified buffer follows.
	c.Call(context.Background(), "fake/contentRefresh", nil, nil)
	d.until("refreshed", func() bool { return strings.HasPrefix(m.b.ed.Text().String(), "// version 1") })
	if m.b.ed.Modified(m.b.saved) {
		t.Error("a refresh is not a change of the user's")
	}
}

func TestSemanticTokensRange(t *testing.T) {
	var sb strings.Builder
	for i := range 1200 {
		fmt.Fprintf(&sb, "var v%d\n", i)
	}
	long := sb.String()
	lineOf := func(m *Model, s syntax.Span) int { return m.b.ed.Text().ByteToLine(s.From) }

	t.Run("range only", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"a.fake": long[:len("var v0\n")*10+len("var v10\n")*90]})
		m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_TOKENS=range")}})
		if err != nil {
			t.Fatal(err)
		}
		d := drive(t, m)
		d.run(m.Init())
		sized(m, 40, 8)
		d.until("the visible lines' tokens", func() bool { return len(m.b.sem.Spans) > 0 && !m.b.semRangeBusy })
		for _, s := range m.b.sem.Spans {
			if l := lineOf(m, s); l >= m.textHeight() {
				t.Fatalf("a token on line %d, below the window", l)
			}
		}
		n := len(m.b.sem.Spans)
		// Going to the end asks for the lines that came into view; the
		// others stay.
		d.press("g e")
		d.until("the end's tokens", func() bool {
			return !m.b.semRangeBusy && len(m.b.sem.Spans) > n && lineOf(m, m.b.sem.Spans[len(m.b.sem.Spans)-1]) == 99
		})
		if lineOf(m, m.b.sem.Spans[0]) != 0 {
			t.Errorf("the first lines' tokens were dropped")
		}
	})

	t.Run("long document", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"a.fake": long})
		m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
		if err != nil {
			t.Fatal(err)
		}
		d := drive(t, m)
		d.run(m.Init())
		sized(m, 40, 8)
		d.until("all tokens", func() bool { return len(m.b.sem.Spans) == 2400 })
		var ops []string
		m.b.docs[0].srv.client.Call(context.Background(), "fake/fileOps", nil, &ops)
		if len(ops) == 0 || !strings.HasPrefix(ops[0], "tokens 0-") {
			t.Errorf("the visible lines were not asked for first: %v", ops)
		}
	})
}

// ctrl+space asks for completions in insert mode, and in normal mode
// enters insert mode first (hang's own keys).
func TestCtrlSpaceCompletes(t *testing.T) {
	// As the terminal reports it.
	if s := (tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}).String(); s != "ctrl+space" {
		t.Fatalf("ctrl+space arrives as %q", s)
	}
	dir := writeFiles(t, map[string]string{"a.fake": "alpha alpine beta\n\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 16)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	d.press("j")
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl})
	d.run(cmd)
	if !m.b.ed.Mode().Insert {
		t.Fatal("ctrl+space in normal mode should enter insert mode")
	}
	d.until("the menu from normal mode", func() bool { return m.comp != nil })
	// One esc closes the menu and leaves insert mode, as in Helix.
	d.press("esc")
	if m.comp != nil || m.b.ed.Mode().Insert {
		t.Fatalf("after esc: menu %v, insert %v", m.comp != nil, m.b.ed.Mode().Insert)
	}
	// ctrl+c only closes it.
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl})
	d.run(cmd)
	d.until("the menu again", func() bool { return m.comp != nil })
	d.press("ctrl+c")
	if m.comp != nil || !m.b.ed.Mode().Insert {
		t.Fatalf("after ctrl+c: menu %v, insert %v", m.comp != nil, m.b.ed.Mode().Insert)
	}
	d.press("esc i")
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl})
	d.run(cmd)
	d.until("the menu from insert mode", func() bool { return m.comp != nil })
	if strings.Contains(m.b.ed.Text().String(), " \n") {
		t.Errorf("ctrl+space typed a space: %q", m.b.ed.Text().String())
	}
}

func TestMonikers(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "func main\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 10)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	d.press("e e : " + keysOfText("lsp-moniker") + " enter")
	want := "fake:pkg.main (export, unique in project)"
	d.until("the moniker", func() bool { return m.message == want })
	if !strings.Contains(frame(m), want) {
		t.Errorf("not shown:\n%s", frame(m))
	}
}

func TestSymbolTreeOpensAtTheCursor(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "func alpha\n\tvar inner\nfunc beta\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 12)
	d.until("open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	d.press("j w w space s")
	d.until("the tree", func() bool { return m.picker != nil && m.picker.Len() == 3 })
	if it, _ := m.picker.Selected(); !strings.HasPrefix(it.Label, "inner") {
		t.Errorf("selected %q", it.Label)
	}
}

// A result told after the wait for it ended is a message of its own, not
// added to the command's.
func TestCommandResultAfterTheWait(t *testing.T) {
	defer func(late time.Duration) { commandLate = late }(commandLate)
	commandLate = 20 * time.Millisecond
	dir := writeFiles(t, map[string]string{"a.fake": "func one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("the document open", func() bool { return len(m.b.docs) == 1 && m.b.docs[0].open })
	c := m.b.docs[0].srv.client
	d.run(m.executeCommand(c, hlsp.Command{Title: "run four", Command: "fake.run", Arguments: []json.RawMessage{json.RawMessage(`"four"`)}}))
	d.until("the wait to end", func() bool { return len(m.lateRuns) == 0 && strings.HasPrefix(m.message, "run four finished in ") })
	if strings.Contains(m.message, "Tests") {
		t.Errorf("the result came within the wait: %q", m.message)
	}
	d.until("the result alone", func() bool { return strings.Contains(m.message, "Tests: 3 passed.") })
	if strings.Contains(m.message, "finished") {
		t.Errorf("message %q", m.message)
	}
}

// space a offers the code lenses on the line first, then the code
// actions; a lens that only shows something is left out.
func TestActionsWithLenses(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "intro\nfunc one\nbody\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	d.until("lenses", func() bool { return len(m.b.lenses.list) == 2 })
	d.press("j space a")
	d.until("the actions", func() bool { return m.picker != nil })
	got := m.picker.Matches()
	if len(got) < 2 || !strings.Contains(got[0], "run one") || strings.Contains(strings.Join(got, "|"), "refs") || !strings.Contains(got[1], "Upper-case") {
		t.Errorf("actions %q", got)
	}
	// Without a lens on the line, only the actions.
	d.press("esc k space a")
	d.until("the actions", func() bool { return m.picker != nil })
	if got := m.picker.Matches(); len(got) == 0 || !strings.Contains(got[0], "Upper-case intro") {
		t.Errorf("actions %q", got)
	}
}

// Typing on with the menu open shows what filtering all the items again
// shows: narrowing among the last matches loses none.
func TestCompletionNarrowing(t *testing.T) {
	var words []string
	for i := 0; i < 300; i++ {
		words = append(words, fmt.Sprintf("%s%d", []string{"alpha", "alpine", "albedo", "aLps", "bale"}[i%5], i))
	}
	dir := writeFiles(t, map[string]string{"a.fake": strings.Join(words, " ") + "\n\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 16)
	d.until("the document open", func() bool { return len(m.bufs[0].docs) == 1 && m.bufs[0].docs[0].open })
	d.press("j i a l")
	d.until("the menu", func() bool { return m.comp != nil })
	sizes := map[int]bool{}
	for _, k := range strings.Fields("p i backspace backspace b e 1 backspace d o 2") {
		d.press(k)
		if m.comp == nil {
			t.Fatalf("after %q the menu closed", k)
		}
		got := slices.Clone(m.comp.shown)
		m.comp.narrowedBy = "" // filter all the items again
		m.refilter()
		if !slices.Equal(got, m.comp.shown) {
			t.Fatalf("after %q: %d shown, all filtered again %d", k, len(got), len(m.comp.shown))
		}
		sizes[len(got)] = true
	}
	if len(sizes) < 4 {
		t.Errorf("the keys hardly change what is shown: %v", sizes)
	}
}
