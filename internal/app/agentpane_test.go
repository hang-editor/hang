package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/agent/agenttest"
)

func TestAgentPane(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "saved\n"})
	path := filepath.Join(dir, "a.txt")
	m, err := Open([]string{path}, Options{Root: dir, Agents: []agent.Config{{Name: "absent", Command: []string{"hang-test-no-such-agent"}}, agenttest.Config()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 100, 30)
	d := drive(t, m)
	pane := func() string {
		if m.agent == nil || m.agent.b == nil {
			return ""
		}
		return m.agent.b.ed.Text().String()
	}
	source := m.b

	// :agent with a prompt starts the first installed agent and sends it.
	d.press(": " + keysOfText("agent hello there") + " enter")
	d.until("the reply", func() bool { return strings.Contains(pane(), "You said: hello there") })
	if !strings.Contains(pane(), "fake-agent 1.0 is ready") || !strings.Contains(pane(), "› hello there") || !strings.Contains(pane(), "∴ thinking") || !strings.Contains(pane(), "◐ answer") {
		t.Errorf("transcript:\n%s", pane())
	}
	d.until("the end of the turn", func() bool { return strings.Contains(m.message, "is done") })
	if m.b != source {
		t.Errorf("the focus moved to the pane")
	}

	// It reads the open buffer, unsaved changes included.
	d.press("% c " + keysOfText("unsaved") + " esc")
	d.press(": " + keysOfText("agent read "+path) + " enter")
	d.until("the read", func() bool { return strings.Contains(pane(), "first line: unsaved") })
	if !strings.Contains(pane(), "⚙ Read "+path) || !strings.Contains(pane(), "✓ Read "+path) {
		t.Errorf("tool call:\n%s", pane())
	}
	d.until("the end of the turn", func() bool { return !m.agent.sess.Working() })

	// In the pane, insert mode types a prompt and enter sends it.
	for _, w := range m.windows() {
		if w.b == m.agent.b {
			m.focus(w)
		}
	}
	d.press("i " + keysOfText("typed here"))
	if !strings.HasSuffix(pane(), "› typed here") {
		t.Errorf("typing shows at the end:\n%s", pane())
	}
	d.press("backspace backspace backspace backspace enter")
	d.until("the typed prompt's reply", func() bool { return strings.Contains(pane(), "You said: typed") })
	d.press("esc")
	d.until("the end of the turn", func() bool { return !m.agent.sess.Working() })

	// Permissions cannot be given yet: the agent hears no choice.
	d.press(": " + keysOfText("agent write "+path+" from agent") + " enter")
	d.until("the refusal", func() bool { return strings.Contains(pane(), "not allowed") })
	d.until("the end of the turn", func() bool { return !m.agent.sess.Working() })

	// :agent-cancel stops a prompt.
	d.press(": " + keysOfText("agent slow") + " enter")
	d.until("work", func() bool { return strings.Contains(pane(), "working") })
	d.press(": " + keysOfText("agent-cancel") + " enter")
	d.until("the cancel", func() bool { return strings.Contains(pane(), "(cancelled)") })

	// :agent-stop stops the agent; the pane stays.
	d.press(": " + keysOfText("agent-stop") + " enter")
	if m.agent != nil || !strings.Contains(m.message, "Stopped") {
		t.Errorf("stop: %v, %q", m.agent, m.message)
	}
}

func TestAgentNoneInstalled(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{{Name: "absent", Command: []string{"hang-test-no-such-agent"}}}}), 80, 10)
	cmdline(m, "agent hi")
	if m.agent != nil || !strings.Contains(m.message, "no agent is installed") {
		t.Errorf("message %q", m.message)
	}
}
