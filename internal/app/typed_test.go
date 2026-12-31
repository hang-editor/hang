package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/diff"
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

func keysOfText(s string) string {
	out := make([]string, 0, len(s))
	for _, r := range s {
		if r == ' ' {
			out = append(out, "space")
		} else {
			out = append(out, string(r))
		}
	}
	return strings.Join(out, " ")
}

func cmdline(m *Model, line string) { press(m, ": "+keysOfText(line)+" enter") }

func TestTypedCommandsPart2(t *testing.T) {
	m := sized(New("a.txt", "c\nb\na\n", Options{Shell: func(_ context.Context, cmd string, in *string) (string, error) {
		if in != nil {
			return strings.ToUpper(*in), nil
		}
		return "out of " + cmd + "\n", nil
	}}), 60, 12)
	txt := func() string { return m.b.ed.Text().String() }
	press(m, "% s . enter")
	cmdline(m, "sort")
	if txt() != "a\nb\nc\n" {
		t.Errorf("sort: %q", txt())
	}
	cmdline(m, "sort -r")
	if txt() != "c\nb\na\n" {
		t.Errorf("sort -r: %q", txt())
	}
	press(m, "esc ,")
	cmdline(m, "sort")
	if !m.isError {
		t.Error("sort with one selection should fail")
	}
	d := drive(t, m)
	d.press(": " + keysOfText("| up") + " enter")
	d.until("the pipe's output", func() bool { return len(m.shells) == 0 })
	if txt() != "C\nb\na\n" {
		t.Errorf("pipe: %q", txt())
	}
	d.press(": " + keysOfText("sh ls") + " enter")
	d.until(":sh's output", func() bool { return len(m.shells) == 0 })
	if m.hover != "out of ls" || m.message != "Command run" {
		t.Errorf("sh: %q %q", m.hover, m.message)
	}
	// yank-join and clear-register.
	press(m, "% s . enter")
	cmdline(m, "yank-join ,")
	if got := m.b.ed.Register("\""); len(got) != 1 || got[0] != "C,b,a" {
		t.Errorf("yank-join: %q", got)
	}
	cmdline(m, "clear-register \"")
	if got := m.b.ed.Register("\""); len(got) != 0 || m.message != "Register \" cleared" {
		t.Errorf("clear-register: %q %q", got, m.message)
	}
	// line-ending converts.
	cmdline(m, "line-ending crlf")
	if txt() != "C\r\nb\r\na\r\n" {
		t.Errorf("line-ending: %q", txt())
	}
	cmdline(m, "line-ending")
	if m.message != "crlf" {
		t.Errorf("line-ending report: %q", m.message)
	}
	cmdline(m, "indent-style 2")
	cmdline(m, "indent-style")
	if m.message != "2 spaces" {
		t.Errorf("indent-style: %q", m.message)
	}
	cmdline(m, "indent-style t")
	cmdline(m, "indent-style")
	if m.message != "tabs" {
		t.Errorf("indent-style tabs: %q", m.message)
	}
	cmdline(m, "lang go")
	cmdline(m, "lang")
	if m.message != "Go" {
		t.Errorf("set-language: %q", m.message)
	}
}

func TestReadCommand(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "xy\n", "in.txt": "IN"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 12)
	press(m, "l")
	cmdline(m, "r in.txt")
	if got := m.b.ed.Text().String(); got != "xyIN\n" { // at the head, after the selected y, as Helix
		t.Errorf("read: %q (%s)", got, m.message)
	}
}

func TestTypedCommandsPart3(t *testing.T) {
	m := sized(New("a.txt", "one two three four five six\n", Options{}), 60, 12)
	press(m, "x")
	cmdline(m, "reflow 10")
	if got := m.b.ed.Text().String(); !strings.Contains(got, "\n") || strings.Count(got, "\n") < 3 {
		t.Errorf("reflow: %q", got)
	}
	cmdline(m, "toggle lsp.display-inlay-hints")
	if m.inlayHints || m.message != "false" {
		t.Errorf("toggle: %v %q", m.inlayHints, m.message)
	}
	cmdline(m, "set lsp.display-inlay-hints true")
	cmdline(m, "get lsp.display-inlay-hints")
	if !m.inlayHints || m.message != "true" {
		t.Errorf("set/get: %v %q", m.inlayHints, m.message)
	}
	cmdline(m, "set nonsense 1")
	if !m.isError {
		t.Error("unknown options fail")
	}
	cmdline(m, "reset-diff-change")
	if !m.isError || !strings.Contains(m.message, "Diff is not available") {
		t.Errorf("reset-diff-change without a base: %q", m.message)
	}
}

func TestResetDiffChange(t *testing.T) {
	m := sized(New("a.txt", "one\nTWO\nthree\nfour\n", Options{}), 60, 12)
	base := "one\ntwo\nthree\n4\n"
	m.b.base = &base
	m.b.ed.SetDiff(diffOf(base, m.b.ed.Text().String()))
	press(m, "j")
	cmdline(m, "diffget")
	if got := m.b.ed.Text().String(); got != "one\ntwo\nthree\nfour\n" || m.message != "Reset 1 change" {
		t.Errorf("reset: %q %q", got, m.message)
	}
}

func diffOf(a, b string) []diff.Hunk { return diff.Compare(a, b) }

func TestThemeCommand(t *testing.T) {
	m := sized(New("a.go", "package main\n", Options{}), 60, 12)
	cmdline(m, "theme")
	if m.message != DefaultTheme {
		t.Errorf("theme: %q", m.message)
	}
	before := frame(m)
	cmdline(m, "theme ansi")
	cmdline(m, "theme")
	if m.message != "ansi" {
		t.Errorf("theme after switching: %q", m.message)
	}
	if frame(m) == before {
		t.Error("the frame should change with the theme")
	}
	cmdline(m, "theme nope")
	if !m.isError || !strings.Contains(m.message, "tokyonight-day") {
		t.Errorf("unknown theme: %q", m.message)
	}
	// A new model starts with its own theme again.
	n := New("b.txt", "", Options{Overrides: Overrides{Theme: "tokyonight-day"}})
	if n.theme != "tokyonight-day" {
		t.Errorf("option: %q", n.theme)
	}
	New("c.txt", "", Options{})
}
