package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/syntax"
)

// run performs a command the way Bubble Tea would, feeding its messages
// back into Update, and returns the messages it delivered.
func run(m *Model, cmd tea.Cmd) []tea.Msg {
	var delivered []tea.Msg
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case nil:
		default:
			delivered = append(delivered, msg)
			_, next := m.Update(msg)
			queue = append(queue, next)
		}
	}
	return delivered
}

func classAt(m *Model, pos int) syntax.Class {
	for _, s := range m.b.hl.In(pos, pos+1) {
		return s.Class
	}
	return syntax.None
}

func TestHighlighting(t *testing.T) {
	m := New("main.go", sample, Options{})
	if classAt(m, 0) != syntax.None {
		t.Fatal("nothing is colored before the lexer ran")
	}
	run(m, m.Init()) // Bubble Tea calls Init before anything else
	sized(m, 40, 10)
	if classAt(m, 0) != syntax.Keyword || m.b.lexed != m.b.ed.Version() {
		t.Fatalf("package should be a keyword: %+v", m.b.hl.In(0, 7))
	}

	// Typing moves the old colors at once; the new lex follows.
	_, cmd := m.Update(keyMsg("i"))
	run(m, cmd)
	_, cmd = m.Update(keyMsg("x"))
	if classAt(m, 1) != syntax.Keyword || m.b.hl.Version != m.b.ed.Version() {
		t.Errorf("old colors should move with the edit: %+v", m.b.hl.In(0, 8))
	}
	if !m.b.lexing || cmd == nil {
		t.Fatal("an edit should start the lexer")
	}
	run(m, cmd)
	if m.b.lexing || m.b.lexed != m.b.ed.Version() {
		t.Errorf("lexed %d, version %d", m.b.lexed, m.b.ed.Version())
	}
	if classAt(m, 0) != syntax.None {
		t.Errorf("xpackage is no keyword: %+v", m.b.hl.In(0, 8))
	}
}

func TestStaleLexResultIsMoved(t *testing.T) {
	m := New("main.go", sample, Options{})
	cmd := m.syncHighlights() // what Init starts
	press(m, "i x x esc")     // edit while the first lex is out
	msg := cmd()
	m.Update(msg)
	if m.b.lexed == m.b.ed.Version() {
		t.Fatal("the first result is for an older version")
	}
	if classAt(m, 2) != syntax.Keyword {
		t.Errorf("the stale result should be moved through the edits: %+v", m.b.hl.In(0, 10))
	}
}

func TestPlainTextHasNoLexer(t *testing.T) {
	m := New("notes.txt", "hello", Options{})
	if m.b.lexer != nil || m.syncHighlights() != nil {
		t.Error("plain text needs no lexer")
	}
}
