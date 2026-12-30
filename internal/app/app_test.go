package app

import (
	"flag"
	"github.com/hang-editor/hang/internal/agent/agenttest"
	"github.com/hang-editor/hang/internal/dap/daptest"
	"github.com/hang-editor/hang/internal/lsp/lsptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/keys"
)

var update = flag.Bool("update", false, "rewrite golden files")

// memClipboard stands in for the system clipboard in tests.
type memClipboard struct{ text, primary string }

func (c *memClipboard) Read(primary bool) (string, error) {
	if primary {
		return c.primary, nil
	}
	return c.text, nil
}

func (c *memClipboard) Write(primary bool, s string) error {
	if primary {
		c.primary = s
	} else {
		c.text = s
	}
	return nil
}

func TestMain(m *testing.M) {
	lsptest.Main()   // the test binary doubles as a fake language server
	agenttest.Main() // and as a fake agent
	daptest.Main()   // and as a fake debug adapter
	systemClipboard = func() editor.Clipboard { return &memClipboard{} }
	os.Exit(m.Run())
}

// press sends keys as the terminal would, written as hang writes keys.
func press(m *Model, seq string) {
	for _, k := range keys.Sequence(seq) {
		m.Update(keyMsg(k))
	}
}

func keyMsg(k string) tea.KeyPressMsg {
	named := map[string]rune{"esc": tea.KeyEscape, "enter": tea.KeyEnter, "backspace": tea.KeyBackspace,
		"tab": tea.KeyTab, "space": tea.KeySpace, "left": tea.KeyLeft, "right": tea.KeyRight,
		"up": tea.KeyUp, "down": tea.KeyDown}
	var key tea.Key
	rest := k
	for {
		switch {
		case strings.HasPrefix(rest, "ctrl+") && len(rest) > 5:
			key.Mod |= tea.ModCtrl
			rest = rest[5:]
			continue
		case strings.HasPrefix(rest, "alt+") && len(rest) > 4:
			key.Mod |= tea.ModAlt
			rest = rest[4:]
			continue
		}
		break
	}
	if c, ok := named[rest]; ok {
		key.Code = c
		if rest == "space" && key.Mod == 0 {
			key.Text = " "
		}
		return tea.KeyPressMsg(key)
	}
	if r := []rune(rest); len(r) == 1 {
		key.Code = r[0]
		if key.Mod == 0 {
			key.Text = rest
		}
		return tea.KeyPressMsg(key)
	}
	// Other named keys (pgup, home, f1, ...) are sent as their names.
	return tea.KeyPressMsg(tea.Key{Code: []rune(k)[0], Text: k})
}

// frame renders the model as plain text, with the cursor marked by "█".
func frame(m *Model) string {
	v := m.View()
	lines := strings.Split(ansi.Strip(v.Content), "\n")
	if c := v.Cursor; c != nil && c.Y < len(lines) {
		r := []rune(lines[c.Y])
		for len(r) <= c.X {
			r = append(r, ' ')
		}
		r[c.X] = '█'
		lines[c.Y] = string(r)
	}
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("frame %s differs\n--- got\n%s--- want\n%s", name, got, want)
	}
}

const sample = "package main\n\nfunc main() {\n\tprintln(\"héllo, 世界\")\n}\n"

func sized(m *Model, w, h int) *Model {
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func TestFrames(t *testing.T) {
	for _, c := range []struct{ name, keys string }{
		{"start", ""},
		{"word", "w w"},
		{"lines", "j j x x"},
		{"wide", "j j j f 世"},
		{"insert", "j j o x space : = space 1"},
		{"goto_popup", "g"},
		{"command_line", ": w q"},
		{"select-all", "%"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := sized(New("main.go", sample, Options{}), 40, 10)
			press(m, c.keys)
			golden(t, c.name, frame(m))
		})
	}
}

func TestScrolling(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 100; i++ {
		b.WriteString(strings.Repeat("x", i%7) + "line\n")
	}
	m := sized(New("long.txt", b.String(), Options{}), 30, 8)
	press(m, "5 0 j")
	golden(t, "scrolled", frame(m))
	press(m, "g e")
	golden(t, "scrolled_end", frame(m))
	press(m, "g g")
	if m.win.top != 0 {
		t.Errorf("g g should scroll to the top, top is %d", m.win.top)
	}
}

func TestHorizontalScrolling(t *testing.T) {
	m := sized(New("wide.txt", strings.Repeat("abcdefghij", 10)+"\n", Options{}), 30, 5)
	m.softWrap = false // horizontal scrolling is for unwrapped lines
	press(m, "g l")
	if m.win.left == 0 {
		t.Fatal("the view should scroll right to the line end")
	}
	golden(t, "scrolled_right", frame(m))
}

func TestSaveAndQuit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.txt")
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 10)
	if !strings.Contains(frame(m), "[new file]") {
		t.Error("opening a missing file should say it is new")
	}
	press(m, "i h i esc")
	if !strings.Contains(frame(m), "new.txt [+]") {
		t.Error("an edited file should be marked modified")
	}
	press(m, ": q enter")
	if m.quitting || !m.isError {
		t.Fatal(":q should refuse to drop unsaved changes")
	}
	press(m, ": w enter")
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "hi" {
		t.Fatalf("saved %q, %v", data, err)
	}
	if m.b.ed.Modified(m.b.saved) || strings.Contains(frame(m), "[+]") {
		t.Error("a saved file is not modified")
	}
	press(m, "u")
	if !m.b.ed.Modified(m.b.saved) {
		t.Error("undo after saving modifies the file again")
	}
	_, cmd := m.Update(keyMsg(":"))
	_ = cmd
	press(m, "q !")
	_, cmd = m.Update(keyMsg("enter"))
	if !m.quitting || cmd == nil {
		t.Error(":q! should quit")
	}
}

func TestSaveKeepsPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script.sh")
	if err := os.WriteFile(path, []byte("echo\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	press(m, "% d : w enter")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 || info.Size() != 0 {
		t.Errorf("mode %v size %d", info.Mode().Perm(), info.Size())
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestUnknownCommand(t *testing.T) {
	m := sized(New("", "x", Options{}), 40, 5)
	press(m, ": n o p e enter")
	if !m.isError || !strings.Contains(m.message, "nope") {
		t.Errorf("message %q", m.message)
	}
	press(m, ": w enter")
	if !m.isError || !strings.Contains(m.message, "no file name") {
		t.Errorf("message %q", m.message)
	}
}

func TestSearchPrompt(t *testing.T) {
	m := sized(New("t.txt", "one two one two\n", Options{}), 40, 6)
	press(m, "/ t w o")
	if !strings.Contains(frame(m), "search: two█") {
		t.Fatalf("prompt line:\n%s", frame(m))
	}
	press(m, "enter")
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 4 || r.To() != 7 {
		t.Errorf("selection %+v", r)
	}
	press(m, "n n")
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 4 || m.message != "Wrapped around document" {
		t.Errorf("selection %+v message %q", r, m.message)
	}
	press(m, "/ ( enter")
	if !m.isError || !strings.Contains(m.message, "Invalid regex") {
		t.Errorf("message %q", m.message)
	}
	press(m, "% s o n e enter")
	if m.b.ed.Selection().Len() != 2 {
		t.Errorf("s should select both matches: %+v", m.b.ed.Selection())
	}
	press(m, "/ x esc")
	if m.promptLine() != "" || m.b.ed.Selection().Len() != 2 {
		t.Error("esc cancels the prompt and keeps the selection")
	}
}

func TestClipboardAndMacros(t *testing.T) {
	m := sized(New("t.txt", "one two\n", Options{}), 40, 6)
	clip := m.shared.Clipboard.(*memClipboard)
	press(m, "w space y")
	if clip.text != "one " { // w selects "one "
		t.Errorf("clipboard %q", clip.text)
	}
	clip.text = "XY"
	press(m, "g h space p")
	if got := m.b.ed.Text().String(); got != "oXYne two\n" {
		t.Errorf("text %q", got)
	}
	press(m, "Q / t w o enter d Q u")
	if !strings.Contains(m.message, "Recorded to register [@]") && m.b.ed.Register("@")[0] != "/two<enter>d" {
		t.Errorf("macro %q", m.b.ed.Register("@"))
	}
	if got := m.b.ed.Register("@"); len(got) != 1 || got[0] != "/two<enter>d" {
		t.Errorf("macro register %q", got)
	}
}
