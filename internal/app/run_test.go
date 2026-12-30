package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/lsp/lsptest"
)

func TestRun(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n"})
	m, err := Open([]string{dir + "/a.txt"}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 24)
	d := drive(t, m)
	edited := m.b
	d.press(": " + keysOfText(`run printf 'x\033[31mred\033[0m\r\n'; ls; exit 3`) + " enter")
	d.until("the command to end", func() bool { return m.job != nil && m.job.cmd == nil })
	out := m.output
	got := out.ed.Text().String()
	if !strings.HasPrefix(got, "$ printf") || !strings.Contains(got, "\nxred\na.txt\n[exit status 3 after ") {
		t.Errorf("output:\n%q", got)
	}
	if m.b != out || !m.visible(out) || len(m.windows()) != 2 {
		t.Errorf("the output should show below, with the focus: %d windows", len(m.windows()))
	}
	if f := frame(m); !strings.Contains(f, "[run] printf") || !strings.Contains(f, "[exit status 3") {
		t.Errorf("frame:\n%s", f)
	}
	if !strings.Contains(m.message, "exit status 3") {
		t.Errorf("message %q", m.message)
	}
	d.press("ctrl+w k")
	if m.b != edited {
		t.Errorf("ctrl+w k went to %s", m.b.name())
	}

	// Again with no command: the same buffer and window, fresh output.
	d.press(": r u n enter")
	d.until("the rerun to end", func() bool { return m.job.cmd == nil && strings.Contains(out.ed.Text().String(), "[exit") })
	if n := strings.Count(out.ed.Text().String(), "a.txt"); n != 1 || len(m.windows()) != 2 || m.output != out {
		t.Errorf("rerun: %d windows, output %q", len(m.windows()), out.ed.Text().String())
	}

	// :run-stop stops a command, and what it started.
	d.press(": " + keysOfText("run echo start; sleep 30; echo never") + " enter")
	d.until("the command to start", func() bool { return strings.Contains(out.ed.Text().String(), "start\n") })
	d.press(": " + keysOfText("run-stop") + " enter")
	d.until("the command to stop", func() bool { return m.job.cmd == nil })
	if got := out.ed.Text().String(); !strings.Contains(got, "[stopped after") || strings.Count(got, "never") != 1 {
		t.Errorf("stopped output %q", got)
	}
	// Close stops a running command.
	d.press(": " + keysOfText("run sleep 30") + " enter")
	m.Close()
	d.until("Close to stop it", func() bool { return m.job.cmd == nil })
	if !strings.Contains(out.ed.Text().String(), "[stopped after") {
		t.Errorf("after Close: %q", out.ed.Text().String())
	}
	// Output is never unsaved work.
	if !m.checkUnsaved() {
		t.Errorf("quitting is refused: %q", m.message)
	}
}

// A character the pipe splits between two reads arrives whole.
func TestRunOutputSplitsCharacters(t *testing.T) {
	m := sized(New("", "", Options{}), 80, 24)
	b := m.addBuffer("", "")
	m.output = b
	j := &runJob{command: "x", out: make(chan []byte), done: make(chan error, 1)}
	m.job = j
	ae := []byte("ä€")
	m.runOutput(runOutput{job: j, data: ae[:1]})
	m.runOutput(runOutput{job: j, data: ae[1:3]})
	m.runOutput(runOutput{job: j, data: ae[3:]})
	if got := b.ed.Text().String(); got != "ä€" {
		t.Errorf("got %q", got)
	}
}

func TestRunInput(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "line one\n"})
	m, err := Open([]string{dir + "/a.txt"}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 24)
	d := drive(t, m)
	d.press(": " + keysOfText("run read a; echo got:$a; cat") + " enter")
	out := m.output
	d.press(": " + keysOfText("run-input hello there") + " enter")
	d.until("the answer", func() bool { return strings.Contains(out.ed.Text().String(), "got:hello there\n") })
	// Without text, the selections are sent: x selects the line.
	d.press("ctrl+w k x : " + keysOfText("run-input") + " enter")
	d.until("cat to echo it", func() bool { return strings.Count(out.ed.Text().String(), "line one\n") == 2 })
	d.press(": " + keysOfText("run-eof") + " enter")
	d.until("cat to end", func() bool { return m.job.cmd == nil })
	got := out.ed.Text().String()
	if !strings.HasPrefix(got, "$ read a") || !strings.Contains(got, "› hello there\ngot:hello there\n› line one\nline one\n[done in") {
		t.Errorf("transcript:\n%s", got)
	}
	d.press(": " + keysOfText("run-input more") + " enter")
	if !strings.Contains(m.message, "nothing is running") {
		t.Errorf("input after the end: %q", m.message)
	}
}

// rust-analyzer's run lenses run with :run, in the runnable's folder.
func TestRunnableLens(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "fn one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_RUNNABLES="+dir)}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 20)
	d.until("the run lens", func() bool { return len(m.b.lenses.list) == 2 }) // and references
	d.press("space L " + keysOfText("run") + " enter")
	d.until("the run to end", func() bool { return m.job != nil && m.job.cmd == nil })
	got := m.output.ed.Text().String()
	if !strings.HasPrefix(got, `$ echo test --package 'it'\''s' -- one --exact`) || !strings.Contains(got, "\ntest --package it's -- one --exact\n[done in") {
		t.Errorf("output:\n%s", got)
	}
	if m.job.dir != dir || strings.Join(m.job.env, " ") != "FAKE_RUN=yes" {
		t.Errorf("dir %q env %v", m.job.dir, m.job.env)
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{"plain-1.0/x": "plain-1.0/x", "a b": "'a b'", "it's": `'it'\''s'`, "": "''"} {
		if got := shellQuote(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// The output pane is read-only; insert mode in it types into the
// running command, as a terminal does.
func TestOutputPaneInsertMode(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 24)
	d := drive(t, m)
	d.press(": " + keysOfText("run cat") + " enter")
	out := m.output
	d.press("ctrl+w j")
	if m.b != out {
		t.Fatal("the output pane should have the focus")
	}
	// Editing commands are refused.
	before := out.ed.Text().String()
	d.press("g g x d")
	if out.ed.Text().String() != before || !strings.Contains(m.message, "read-only") {
		t.Errorf("deleting in the output pane: %q, %q", out.ed.Text().String(), m.message)
	}
	d.press("u")
	if out.ed.Text().String() != before {
		t.Errorf("undo in the output pane: %q", out.ed.Text().String())
	}

	// Insert mode types a line: backspace takes back, enter sends.
	d.press("esc i h x backspace i enter")
	d.until("cat to answer", func() bool { return strings.HasSuffix(out.ed.Text().String(), "$ cat\n› hi\nhi\n") })
	// Pasting sends whole lines and keeps the rest typed.
	_, cmd := m.Update(tea.PasteMsg{Content: "p1\np2"})
	d.run(cmd)
	d.until("the pasted line", func() bool { return strings.HasSuffix(out.ed.Text().String(), "› p1\n› p2p1\n") })
	if m.job.typed != "p2" {
		t.Errorf("kept %q", m.job.typed)
	}
	// After the command printed, typing on is marked again.
	d.press("q")
	if got := out.ed.Text().String(); !strings.HasSuffix(got, "› p2p1\n› q") || m.job.typed != "p2q" {
		t.Errorf("typing after output: %q, kept %q", got, m.job.typed)
	}
	// ctrl+d sends the rest and ends the input; cat ends.
	d.press("ctrl+d")
	d.until("cat to end", func() bool { return m.job.cmd == nil })
	if got := out.ed.Text().String(); !strings.Contains(got, "› p1\n› p2p1\n› qp2q\n[done in") {
		t.Errorf("after ctrl+d:\n%q", got)
	}
	if !out.ed.Mode().Insert {
		t.Fatal("still in insert mode")
	}
	d.press("z")
	if !strings.Contains(m.message, "nothing running reads input") || strings.HasSuffix(out.ed.Text().String(), "z") {
		t.Errorf("typing after the end: %q", m.message)
	}
	d.press("esc")
	if out.ed.Mode().Insert {
		t.Error("esc should leave insert mode")
	}
}

func TestRunnablesPicker(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "fn one\nfn two\n", "b.txt": "plain\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.txt")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_RUNNABLES="+dir)}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 20)
	d.until("the server", func() bool { return len(m.b.docs) > 0 && m.b.docs[0].open && m.b.docs[0].srv.client != nil })
	d.press(": " + keysOfText("rust-runnables") + " enter")
	d.until("the picker", func() bool { return m.picker != nil && m.pickerKind == "runnables" })
	if got := strings.Join(m.picker.Matches(), ","); got != "test one,test two" {
		t.Errorf("runnables %q", got)
	}
	d.press("down enter")
	d.until("the run to end", func() bool { return m.job != nil && m.job.cmd == nil })
	if got := m.output.ed.Text().String(); !strings.Contains(got, "\ntest --package it's -- two --exact\n[done in") {
		t.Errorf("output:\n%s", got)
	}

	// A buffer without such a server says so.
	for _, b := range m.bufs {
		if filepath.Base(b.path) == "b.txt" {
			m.show(b)
		}
	}
	d.press(": " + keysOfText("rust-runnables") + " enter")
	if !strings.Contains(m.message, "no language server offers runnables") {
		t.Errorf("message %q", m.message)
	}
}

// :lsp-workspace-command picks a command the buffer's servers offer, or
// runs one by name.
func TestWorkspaceCommands(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n", "b.txt": "y\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.txt")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 20)
	d.until("the server", func() bool { return len(m.b.docs) > 0 && m.b.docs[0].open && m.b.docs[0].srv.client != nil })
	c := m.b.docs[0].srv.client
	hellos := func() int {
		var ops []string
		c.Call(context.Background(), "fake/fileOps", nil, &ops)
		return strings.Count(strings.Join(ops, " "), "hello")
	}
	// The : prompt completes the names; arguments are left alone.
	if start, got := m.completeCommandLine(":", "lsp-workspace-command fake.h"); start != 22 || strings.Join(got, " ") != "fake.hello" {
		t.Errorf("completed %d %q", start, got)
	}
	if _, got := m.completeCommandLine(":", "lsp-workspace-command "); strings.Join(got, " ") != "fake.hello fake.makeFile fake.run fake.withArgs" {
		t.Errorf("all names %q", got)
	}
	if _, got := m.completeCommandLine(":", "lsp-workspace-command fake.withArgs fa"); got != nil {
		t.Errorf("arguments completed: %q", got)
	}
	d.press(": " + keysOfText("lsp-workspace-command") + " enter")
	if m.picker == nil || m.pickerKind != "workspace_commands" {
		t.Fatalf("no picker: %q", m.message)
	}
	if got := strings.Join(m.picker.Matches(), "|"); !strings.Contains(got, "fake.hello     fake") || !strings.Contains(got, "fake.makeFile  fake") {
		t.Errorf("commands %q", got)
	}
	d.press("h e l l o enter")
	d.until("the command to run", func() bool { return hellos() == 1 })
	d.press(": " + keysOfText("lsp-workspace-command fake.hello") + " enter")
	d.until("it to run by name", func() bool { return hellos() == 2 })
	// It says when it is done.
	d.until("the end", func() bool { return strings.Contains(m.message, "fake.hello finished in ") })
	if m.isError {
		t.Errorf("fake.hello failed: %q", m.message)
	}
	// Arguments are JSON values or words; %{buffer_uri} is the file's.
	ops := func() string {
		var out []string
		c.Call(context.Background(), "fake/fileOps", nil, &out)
		return strings.Join(out, "\n")
	}
	d.press(": " + keysOfText("lsp-workspace-command fake.withArgs") + " enter")
	d.until("the argument error", func() bool { return strings.Contains(m.message, "got 0 JSON arguments") })
	if !strings.Contains(m.message, "give them as JSON: :lsp-workspace-command fake.withArgs <arguments>") {
		t.Errorf("no hint: %q", m.message)
	}
	d.press(": " + keysOfText(`lsp-workspace-command fake.withArgs {"URI": "%{buffer_uri}", "Tests": ["TestX"]} word 3 true`) + " enter")
	uri := hlsp.URI(filepath.Join(dir, "a.fake"))
	want := `args {"URI":"` + uri + `","Tests":["TestX"]} "word" 3 true`
	for i := 0; i < 100 && !strings.Contains(ops(), want); i++ {
		d.press("") // let the command finish
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(ops(), want) {
		t.Fatalf("arguments:\n%s\nwant %s", ops(), want)
	}
	// A result shows in the status line, and whole in the popup.
	d.until("the result", func() bool { return strings.Contains(m.message, "fake.withArgs finished in ") })
	if !strings.Contains(m.message, `"passed":4`) || !strings.Contains(m.hover, "fake.withArgs:\n{\n  \"failed\": 0,\n  \"passed\": 4\n}") {
		t.Errorf("result: %q, popup %q", m.message, m.hover)
	}
	d.press(": " + keysOfText(`lsp-workspace-command fake.withArgs {"open`) + " enter")
	if !strings.Contains(m.message, "argument 1 is not JSON") {
		t.Errorf("bad JSON: %q", m.message)
	}
	d.press(": " + keysOfText("lsp-workspace-command nope") + " enter")
	if !strings.Contains(m.message, "offers nope") {
		t.Errorf("unknown command: %q", m.message)
	}
	for _, b := range m.bufs {
		if filepath.Base(b.path) == "b.txt" {
			m.show(b)
		}
	}
	d.press(": " + keysOfText("lsp-workspace-command") + " enter")
	if !strings.Contains(m.message, "offers commands") {
		t.Errorf("no server: %q", m.message)
	}
}

// rust-analyzer's references lenses show their places in the locations
// picker.
func TestShowReferencesLens(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "fn one\nx\nuse one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_RUNNABLES="+dir)}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 20)
	d.until("the lenses", func() bool { return len(m.b.lenses.list) == 2 })
	d.press("space L")
	if m.picker == nil {
		t.Fatalf("no lens picker: %q", m.message)
	}
	d.press(keysOfText("references") + " enter")
	d.until("the references", func() bool { return m.picker != nil && m.pickerKind == "locations" })
	if got := strings.Join(m.picker.Matches(), "|"); !strings.Contains(got, "a.fake:1:1  fn one") || !strings.Contains(got, "a.fake:3:1  use one") {
		t.Errorf("references %q", got)
	}
	d.press("down enter")
	if r := m.b.ed.Selection().PrimaryRange(); m.b.ed.Text().ByteToLine(r.Cursor(m.b.ed.Text())) != 2 {
		t.Errorf("cursor on line %d", m.b.ed.Text().ByteToLine(r.Cursor(m.b.ed.Text())))
	}
}

// rust-analyzer's debug lens builds with cargo, without running, then
// debugs the program cargo built.
func TestDebugRunnable(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"lib.rs":   "fn one\n",
		"prog.bin": "a\nb\nc\n",
		// A cargo that reports what it was asked and the program it built.
		"cargo.sh": "#!/bin/sh\necho \"$@\" > \"$(dirname \"$0\")/asked\"\n" +
			"echo '{\"reason\":\"compiler-artifact\",\"executable\":null}'\n" +
			"echo '{\"reason\":\"compiler-artifact\",\"executable\":\"'\"$(dirname \"$0\")\"'/prog.bin\"}'\n" +
			"echo '{\"reason\":\"build-finished\",\"success\":true}'\n",
	})
	cargo := filepath.Join(dir, "cargo.sh")
	if err := os.Chmod(cargo, 0o755); err != nil {
		t.Fatal(err)
	}
	dbg := fakeDebugger()
	dbg.Files = []string{".rs"}
	m, err := Open([]string{filepath.Join(dir, "lib.rs")}, Options{Debuggers: []Debugger{dbg}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 80, 20)
	runnable, _ := json.Marshal(map[string]any{"label": "test one", "kind": "cargo", "args": map[string]any{
		"overrideCargo": cargo, "cwd": dir, "environment": map[string]string{"FAKE_RUN": "yes"},
		"cargoArgs": []string{"test", "--package", "x"}, "executableArgs": []string{"one", "--exact"}}})
	d.run(m.executeCommand(nil, hlsp.Command{Command: "rust-analyzer.debugSingle", Arguments: []json.RawMessage{runnable}}))
	d.until("the program's arguments", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "args [one --exact] cwd "+dir+" env [FAKE_RUN=yes]") {
				return true
			}
		}
		return false
	})
	asked, _ := os.ReadFile(filepath.Join(dir, "asked"))
	if got := strings.TrimSpace(string(asked)); got != "test --package x --no-run --message-format=json" {
		t.Errorf("cargo was asked %q", got)
	}
	if m.lastDebug == nil || m.lastDebug.program != filepath.Join(dir, "prog.bin") {
		t.Errorf("debugged %+v", m.lastDebug)
	}
}

func TestCargoExecutable(t *testing.T) {
	two := "{\"reason\":\"compiler-artifact\",\"executable\":\"/t/a\"}\n{\"reason\":\"compiler-artifact\",\"executable\":\"/t/b\"}\n"
	if _, err := cargoExecutable([]byte(two)); err == nil || !strings.Contains(err.Error(), "2 programs (a, b)") {
		t.Errorf("two: %v", err)
	}
	if _, err := cargoExecutable([]byte("{\"reason\":\"build-finished\"}\n")); err == nil {
		t.Error("none: no error")
	}
}
