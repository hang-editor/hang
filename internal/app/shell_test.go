package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
	"typefox.dev/lsp"
)

func TestShellCommands(t *testing.T) {
	var got []string
	fake := func(_ context.Context, cmd string, input *string) (string, error) {
		in := "<nil>"
		if input != nil {
			in = *input
		}
		got = append(got, cmd+":"+in)
		if cmd == "fail" {
			return "", errors.New("Shell command failed: status 1")
		}
		return "OUT\n", nil
	}
	m := sized(New("a.txt", "foo bar\n", Options{Shell: fake}), 40, 10)
	d := drive(t, m)
	d.press("w | u p enter")
	d.until("the pipe's output", func() bool { return len(m.shells) == 0 })
	if s := m.b.ed.Text().String(); s != "OUTbar\n" || len(got) != 1 || got[0] != "up:foo " {
		t.Fatalf("pipe: %q %q", s, got)
	}
	d.press("! f a i l enter")
	d.until("the failure", func() bool { return len(m.shells) == 0 })
	if s := m.b.ed.Text().String(); s != "OUTbar\n" || m.message != "Shell command failed: status 1" {
		t.Errorf("failure: %q %q", s, m.message)
	}
	// One undo step per command.
	press(m, "u")
	if s := m.b.ed.Text().String(); s != "foo bar\n" {
		t.Errorf("undo: %q", s)
	}
}

func TestDefaultShell(t *testing.T) {
	m := sized(New("a.txt", "foo bar\n", Options{}), 40, 10)
	d := drive(t, m)
	d.press("x | t r space a - z space A - Z enter")
	d.until("tr's output", func() bool { return len(m.shells) == 0 })
	if s := m.b.ed.Text().String(); s != "FOO BAR\n" {
		t.Errorf("sh: %q", s)
	}
}

// A shell command runs in the background: keys keep working, the text
// waits for its output, esc stops it, and output reaches its buffer
// after the focus moved on.
func TestShellInBackground(t *testing.T) {
	release := make(chan struct{})
	fake := func(ctx context.Context, cmd string, input *string) (string, error) {
		select {
		case <-release:
			return "OUT", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	dir := writeFiles(t, map[string]string{"a.txt": "foo bar\n", "b.txt": "other\n"})
	m, err := Open([]string{dir + "/a.txt", dir + "/b.txt"}, Options{Shell: fake})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 60, 12)
	d := drive(t, m)
	a := m.b
	d.press("w | s l o w enter")
	if len(m.shells) != 1 || !strings.Contains(m.message, "esc stops it") {
		t.Fatalf("running: %d running, %q", len(m.shells), m.message)
	}
	d.press("l i x")
	if got := a.ed.Text().String(); got != "foo bar\n" || !strings.Contains(m.message, "slow is still running") {
		t.Errorf("typing while it runs: %q, %q", got, m.message)
	}
	d.press("esc esc")
	d.until("the command stopped", func() bool { return len(m.shells) == 0 })
	if got := a.ed.Text().String(); got != "foo bar\n" || m.message != "Stopped slow" {
		t.Errorf("stopped: %q, %q", got, m.message)
	}
	d.press("i x esc")
	if got := a.ed.Text().String(); got == "foo bar\n" {
		t.Error("the text cannot be edited after the command stopped")
	}
	d.press("u g g w | s l o w enter")
	d.press("space b")
	d.press(keysOfText("b.txt") + " enter")
	if m.b == a {
		t.Fatal("the focus did not move on")
	}
	close(release)
	d.until("the output", func() bool { return len(m.shells) == 0 })
	if got := a.ed.Text().String(); got != "OUTbar\n" {
		t.Errorf("the output reached %q", got)
	}
}

// While a shell command runs for a buffer, what would change its text
// says it cannot, rather than seeming done: writing, reloading, an
// agent's write.
func TestBusyBufferRefuses(t *testing.T) {
	release := make(chan struct{})
	fake := func(ctx context.Context, cmd string, input *string) (string, error) {
		select {
		case <-release:
			return "OUT", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	dir := writeFiles(t, map[string]string{"a.txt": "foo bar  \n", ".editorconfig": "[*]\ntrim_trailing_whitespace = true\n"})
	path := dir + "/a.txt"
	m, err := Open([]string{path}, Options{Shell: fake})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 60, 12)
	d := drive(t, m)
	d.press("w | s l o w enter")
	d.press(": w enter")
	if !m.isError || !strings.Contains(m.message, "Not written") {
		t.Errorf(":w while it runs: %q", m.message)
	}
	if err := os.WriteFile(path, []byte("changed on disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.press(": " + keysOfText("reload") + " enter")
	if !m.isError || m.b.ed.Text().String() != "foo bar  \n" {
		t.Errorf(":reload while it runs: %q, %q", m.message, m.b.ed.Text().String())
	}
	if err := m.agentWriteFile(path, "agent\n"); err == nil {
		t.Error("an agent's write went through while the command ran")
	}
	if data, _ := os.ReadFile(path); string(data) != "changed on disk\n" {
		t.Errorf("the file holds %q", data)
	}
	close(release)
	d.until("the output", func() bool { return len(m.shells) == 0 })
	d.press(": w enter")
	if !strings.Contains(m.message, "changed on disk") {
		t.Errorf("writing over the change on disk: %q", m.message)
	}
}

// Commands that leave the text as it is (alt+|, $) do not lock it, and
// their end does not unlock the text for one that does; closing a
// buffer stops what runs for it.
func TestShellLocks(t *testing.T) {
	releases := map[string]chan struct{}{"pipe": make(chan struct{}), "to": make(chan struct{})}
	stopped := make(chan string, 4)
	fake := func(ctx context.Context, cmd string, input *string) (string, error) {
		select {
		case <-releases[cmd]:
			return "OUT", nil
		case <-ctx.Done():
			stopped <- cmd
			return "", ctx.Err()
		}
	}
	m := sized(New("a.txt", "foo bar\n", Options{Shell: fake}), 60, 12)
	defer m.Close()
	d := drive(t, m)
	b := m.b
	b.ed.ReadOnly = true // as the output pane
	d.press("alt+| t o enter")
	writable(b, func() {
		if err := b.ed.ApplyEdits([]text.Edit{{From: 0, To: 0, Text: "more "}}); err != nil {
			t.Errorf("writing into a read-only pane while alt+| runs: %v", err)
		}
	})
	b.ed.ReadOnly = false
	d.press("w | p i p e enter")
	close(releases["to"])
	d.until("alt+| ended", func() bool { return len(m.shells) == 1 })
	if b.ed.Busy() != "pipe" {
		t.Errorf("after alt+| ended, the pipe's lock is %q", b.ed.Busy())
	}
	cmdline(m, "buffer-close!")
	select {
	case cmd := <-stopped:
		if cmd != "pipe" {
			t.Errorf("closing stopped %q", cmd)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("closing the buffer did not stop its command")
	}
}

// A buffer a shell command keeps from changing is left alone by edits
// across files: a project replace skips it and says so, a server's
// workspace edit (a rename) is refused before it changed any file.
func TestEditsAcrossFilesSkipBusyBuffers(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "foo\n", "b.txt": "foo\n"})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 16)
	txt := func(path string) string { return m.bufferOf(path).ed.Text().String() }
	m.bufferOf(a).ed.SetBusy("sleep")

	d.press(": " + keysOfText("replace-all foo bar") + " enter")
	d.until("the Replace picker", func() bool { return m.picker != nil && m.pickerKind == "replace" })
	d.press("enter")
	if txt(a) != "foo\n" || txt(b) != "bar\n" {
		t.Errorf("after replacing, a.txt %q, b.txt %q", txt(a), txt(b))
	}
	if !m.isError || !strings.Contains(m.message, "a.txt (sleep is running there)") {
		t.Errorf("message %q", m.message)
	}

	m.bufferOf(a).ed.SetBusy("")
	m.bufferOf(b).ed.SetBusy("sleep")
	err = m.applyWorkspaceEdit(&hlsp.Client{}, hlsp.WorkspaceEdit{Changes: []hlsp.DocumentChange{
		{URI: hlsp.URI(a), Edits: []lsp.TextEdit{{NewText: "x"}}},
		{URI: hlsp.URI(b), Edits: []lsp.TextEdit{{NewText: "x"}}},
	}})
	if err == nil || !strings.Contains(err.Error(), "nothing edited: sleep is still running in b.txt") {
		t.Errorf("workspace edit: %v", err)
	}
	if txt(a) != "foo\n" || txt(b) != "bar\n" {
		t.Errorf("after the refused workspace edit, a.txt %q, b.txt %q", txt(a), txt(b))
	}
}
