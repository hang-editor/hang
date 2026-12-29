package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/lsp/lsptest"
)

func TestCopilotSignIn(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n"})
	cfg := lsptest.Config(".fake", "HANG_FAKE_LSP_COPILOT=1")
	cfg.Name = "copilot"
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 20)
	// Not signed in: the status line says so, and how to.
	d.until("the status", func() bool { return strings.Contains(m.message, "You are not signed into GitHub. (:copilot-sign-in)") })
	if !m.isError {
		t.Error("not being signed in should show as an error")
	}
	srv := m.copilot()
	ops := func() []string {
		var out []string
		srv.client.Call(context.Background(), "fake/fileOps", nil, &out)
		return out
	}

	// Signing in: the code is copied and shown; going on finishes it.
	d.press(": " + keysOfText("copilot-sign-in") + " enter")
	d.until("the question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	if got := strings.Join(m.picker.Matches(), "|"); got != "Open GitHub to enter ABCD-EFGH|Cancel" {
		t.Errorf("actions %q", got)
	}
	if code, _ := m.shared.Clipboard.Read(false); code != "ABCD-EFGH" {
		t.Errorf("clipboard %q", code)
	}
	if !strings.Contains(m.message, "enter the code ABCD-EFGH (copied) at GitHub") {
		t.Errorf("message %q", m.message)
	}
	d.press("enter")
	d.until("signed in", func() bool { return m.message == "Signed in to Copilot" })
	d.until("the new status", func() bool { return srv.status.Kind == "Normal" })
	if !slices.Contains(ops(), "finished sign-in") {
		t.Errorf("ops %v", ops())
	}

	// Canceling does not go on to GitHub.
	d.press(": " + keysOfText("copilot-sign-in") + " enter")
	d.until("the question again", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	d.press("down enter")
	d.until("canceled", func() bool { return m.message == "Copilot sign-in canceled" })
	if n := strings.Count(strings.Join(ops(), " "), "finished sign-in"); n != 1 {
		t.Errorf("finished %d times", n)
	}

	d.press(": " + keysOfText("copilot-sign-out") + " enter")
	d.until("signed out", func() bool { return srv.status.Kind == "Error" && slices.Contains(ops(), "signed out") })
}

func TestCopilotSignInWithoutServer(t *testing.T) {
	m := sized(New("", "", Options{}), 80, 20)
	m.runCommand("copilot-sign-in")
	if !strings.Contains(m.message, "no Copilot server is running") {
		t.Errorf("message %q", m.message)
	}
}

// Copilot hears which of its documents is shown.
func TestCopilotFocus(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n", "b.fake": "y\n", "c.txt": "z\n"})
	cfg := lsptest.Config(".fake", "HANG_FAKE_LSP_COPILOT=1")
	cfg.Name = "copilot"
	m, err := Open([]string{filepath.Join(dir, "a.fake"), filepath.Join(dir, "b.fake"), filepath.Join(dir, "c.txt")}, Options{Servers: []hlsp.ServerConfig{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	d.until("the server", func() bool { return m.copilot() != nil })
	focus := func() string {
		var ops, out []string
		m.copilot().client.Call(context.Background(), "fake/fileOps", nil, &ops)
		for _, o := range ops {
			if strings.HasPrefix(o, "focus ") {
				out = append(out, strings.TrimPrefix(o, "focus "))
			}
		}
		return strings.Join(out, " ")
	}
	d.until("the first focus", func() bool { return focus() == "a.fake" })
	show := func(name string) {
		for _, b := range m.bufs {
			if filepath.Base(b.path) == name {
				m.show(b)
			}
		}
		d.press("l") // any key, for an update
	}
	show("b.fake")
	d.until("b", func() bool { return focus() == "a.fake b.fake" })
	show("c.txt")
	d.until("none", func() bool { return focus() == "a.fake b.fake none" })
	show("c.txt")
	show("a.fake")
	d.until("a again, once", func() bool { return focus() == "a.fake b.fake none a.fake" })
}

// :lsp-log shows what the buffer's servers logged, Copilot's statuses
// included, read-only.
func TestLSPLog(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "x\n"})
	cfg := lsptest.Config(".fake", "HANG_FAKE_LSP_COPILOT=1")
	cfg.Name = "copilot"
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 20)
	d.until("the status", func() bool { return m.copilot() != nil && m.copilot().status.Kind == "Error" })
	d.press(": w enter")
	d.until("the save to be logged", func() bool { return len(m.copilot().log) >= 2 })
	d.press(": " + keysOfText("lsp-log") + " enter")
	got := m.b.ed.Text().String()
	for _, want := range []string{"── copilot (", ", running\n", "status Error: You are not signed into GitHub.\n", "saved "} {
		if !strings.Contains(got, want) {
			t.Errorf("log lacks %q:\n%s", want, got)
		}
	}
	if m.b.name() != "[log] language servers" || !m.b.ed.ReadOnly {
		t.Errorf("buffer %q read-only %v", m.b.name(), m.b.ed.ReadOnly)
	}
	// From the log buffer, which no server serves, all servers' logs;
	// the same buffer is reused.
	n := len(m.bufs)
	d.press(": " + keysOfText("lsp-log") + " enter")
	if len(m.bufs) != n || !strings.Contains(m.b.ed.Text().String(), "── copilot (") {
		t.Errorf("%d buffers, log:\n%s", len(m.bufs), m.b.ed.Text().String())
	}
}
