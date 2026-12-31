package app

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/editor"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"typefox.dev/lsp"
)

// A language server's edits to a file with CRLF line breaks get CRLF line
// breaks too, whichever the server sent.
func TestServerEditsKeepCRLF(t *testing.T) {
	ed := editor.NewHelix("a\r\nb\r\n")
	ed.SetLineEnding("")
	edits := []lsp.TextEdit{
		{Range: lsp.Range{Start: lsp.Position{Line: 1}, End: lsp.Position{Line: 1}}, NewText: "x\ny\r\n"},
	}
	if err := applyTextEdits(ed, edits, lsp.UTF16); err != nil {
		t.Fatal(err)
	}
	if got := ed.Text().String(); got != "a\r\nx\r\ny\r\nb\r\n" {
		t.Errorf("got %q", got)
	}
	// A file with line feeds keeps what the server sent.
	ed = editor.NewHelix("a\nb\n")
	ed.SetLineEnding("")
	if err := applyTextEdits(ed, edits, lsp.UTF16); err != nil {
		t.Fatal(err)
	}
	if got := ed.Text().String(); got != "a\nx\ny\r\nb\n" {
		t.Errorf("line feeds: %q", got)
	}
}

// A snippet's stops move with the line breaks its text gains.
func TestCRLFStops(t *testing.T) {
	s := "if x {\n\t$\n}\r\n$"
	// The stops: "x" at 3, the empty one inside the braces, and the end.
	stops := [][]hlsp.Span{{{From: 3, To: 4}}, {{From: 8, To: 8}}, {{From: len(s), To: len(s)}}}
	got := fmt.Sprint(crlfStops(s, stops))
	if want := fmt.Sprint([][]hlsp.Span{{{From: 3, To: 4}}, {{From: 9, To: 9}}, {{From: len(s) + 2, To: len(s) + 2}}}); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Text pasted into a file with CRLF line breaks gets CRLF line breaks:
// from the clipboard, from a register filled elsewhere, and from the
// terminal.
func TestPasteKeepsCRLF(t *testing.T) {
	m := sized(New("t.txt", "one\r\ntwo\r\n", Options{}), 40, 6)
	m.b.ed.SetLineEnding("")
	clip := m.shared.Clipboard.(*memClipboard)
	clip.text = "a\nb\n"
	press(m, "space p")
	if got := m.b.ed.Text().String(); got != "one\r\na\r\nb\r\ntwo\r\n" {
		t.Errorf("clipboard: %q", got)
	}
	m.b.ed.SetRegister("x", []string{"c\nd"})
	press(m, "\" x R")
	if got := m.b.ed.Text().String(); strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Errorf("register: %q", got)
	}
	press(m, "g g i")
	m.Update(tea.PasteMsg{Content: "e\nf"})
	if got := m.b.ed.Text().String(); !strings.HasPrefix(got, "e\r\nf") {
		t.Errorf("terminal: %q", got)
	}
}
