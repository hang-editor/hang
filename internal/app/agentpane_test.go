package app

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/hang-editor/hang/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/agent/agenttest"
)

func TestAgentPane(t *testing.T) {
	agentShowTimeAfter, agentTickEvery = 0, 10*time.Millisecond
	defer func() { agentShowTimeAfter, agentTickEvery = 2*time.Second, time.Second }()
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
	if m.b != m.agent.b {
		t.Errorf("the new pane does not have the focus")
	}
	d.press("ctrl+w k")
	if m.b != source {
		t.Fatalf("ctrl+w k went to %s", m.b.name())
	}
	// The pane, not shown in the focused window, is highlighted as
	// Markdown.
	d.press(": " + keysOfText("agent some `code`") + " enter")
	d.until("highlights", func() bool {
		b := m.agent.b
		return strings.Contains(pane(), "You said: some `code`") && !m.agent.working && b.lexed == b.ed.Version() && len(b.hl.Spans) > 0
	})
	if m.agent.b.lexer.Config().Name != "markdown" {
		t.Errorf("lexer %s", m.agent.b.lexer.Config().Name)
	}

	// It reads the open buffer, unsaved changes included.
	d.press("% c " + keysOfText("unsaved") + " esc")
	d.press(": " + keysOfText("agent read "+path) + " enter")
	d.until("the read", func() bool { return strings.Contains(pane(), "first line: unsaved") })
	if strings.Contains(pane(), "⚙ Read") || !strings.Contains(pane(), "✓ Read "+path) {
		t.Errorf("tool call:\n%s", pane())
	}
	d.until("the end of the turn", func() bool { return !m.agent.working })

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
	d.until("the end of the turn", func() bool { return !m.agent.working })

	// A permission request asks in a picker, previewing the change.
	d.press(": " + keysOfText("agent write "+path+" from agent") + " enter")
	d.until("the question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	if !strings.Contains(m.message, "asks: Write "+path) || !strings.Contains(pane(), "? Write "+path) {
		t.Errorf("question %q:\n%s", m.message, pane())
	}
	it, _ := m.picker.Selected()
	p := m.previewOf(it.Value)
	if p == nil || !p.diff || strings.Join(p.lines, "\n") != "@@ "+displayPath(path)+" (new file)\n+from agent" {
		t.Errorf("preview %+v", p)
	}
	d.press("enter") // Allow
	d.until("the write", func() bool { return strings.Contains(pane(), "wrote "+path) })
	if got := source.ed.Text().String(); got != "from agent\n" || source.ed.Modified(source.saved) {
		t.Errorf("buffer %q, modified %v", got, source.ed.Modified(source.saved))
	}
	if data, _ := os.ReadFile(path); string(data) != "from agent\n" {
		t.Errorf("file %q", data)
	}
	if !strings.Contains(pane(), "→ Allow") {
		t.Errorf("answer:\n%s", pane())
	}
	d.until("the end of the turn", func() bool { return !m.agent.working })

	// esc answers nothing: the agent hears no choice.
	d.press(": " + keysOfText("agent write "+path+" again") + " enter")
	d.until("the question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	d.press("esc")
	d.until("the refusal", func() bool { return strings.Contains(pane(), "not allowed") })
	d.until("the end of the turn", func() bool { return !m.agent.working })
	if !strings.Contains(pane(), "→ no answer") || source.ed.Text().String() != "from agent\n" {
		t.Errorf("after esc %q:\n%s", source.ed.Text().String(), pane())
	}

	// What the agent changes itself shows when its tool call ends.
	d.press(": " + keysOfText("agent edit "+path+" edited on disk") + " enter")
	d.until("the reload", func() bool { return source.ed.Text().String() == "edited on disk\n" })
	d.until("the end of the turn", func() bool { return !m.agent.working })

	// :agent-cancel stops a prompt.
	d.press(": " + keysOfText("agent slow") + " enter")
	d.until("the command", func() bool { return strings.Contains(pane(), "⚙ sleep forever") })
	// It shows for how long it has been running.
	d.until("the time", func() bool { return strings.Contains(pane(), "⚙ sleep forever (") && strings.Contains(pane(), "s)") })
	if strings.Contains(pane(), "⚙ Terminal") {
		t.Errorf("the tool's first title stayed:\n%s", pane())
	}
	// A prompt given meanwhile goes when the agent is done.
	d.press(": " + keysOfText("agent afterwards") + " enter")
	if !strings.Contains(m.message, "The prompt goes when") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent-cancel") + " enter")
	d.until("the cancel", func() bool { return strings.Contains(pane(), "(cancelled)") })
	// The command running then does not look as if it still ran.
	if !strings.Contains(pane(), "\n⊘ sleep forever (did not finish)\n") || strings.Contains(pane(), "⚙ sleep") {
		t.Errorf("transcript:\n%s", pane())
	}
	d.until("the waiting prompt", func() bool { return strings.Contains(pane(), "You said: afterwards") })
	if strings.Index(pane(), "(cancelled)") > strings.Index(pane(), "› afterwards") {
		t.Errorf("order:\n%s", pane())
	}
	d.until("the end of the turn", func() bool { return !m.agent.working })

	// A call left behind by text after it is named after them.
	d.press(": " + keysOfText("agent abandon") + " enter")
	d.until("the end of the turn", func() bool { return strings.Contains(pane(), "never mind") && !m.agent.working })
	if !strings.Contains(pane(), "never mind\n⊘ did not finish: lost search") {
		t.Errorf("transcript:\n%s", pane())
	}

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

func TestDiffLines(t *testing.T) {
	before := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	after := "1\n2\nthree\n4\n5\n6\n7\n8\nnine\n"
	got := strings.Join(diffLines(before, after), "|")
	want := " 1| 2|-3|+three| 4| 5|@@| 7| 8|-9|+nine"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := strings.Join(diffLines("", "a\n"), "|"); got != "+a" {
		t.Errorf("new file %q", got)
	}
}

func TestDiffLinesFarDown(t *testing.T) {
	if got := strings.Join(diffLines("1\n2\n3\n4\n5\n", "1\n2\n3\n4\nfive\n"), "|"); got != "@@ line 3| 3| 4|-5|+five" {
		t.Errorf("got %q", got)
	}
}

func TestAgentChoice(t *testing.T) {
	second := agenttest.Config()
	second.Name = "second"
	absent := agent.Config{Name: "absent", Command: []string{"hang-test-no-such-agent"}}
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{absent, agenttest.Config(), second}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }

	cmdline(m, "set agent sceond")
	if !strings.Contains(m.message, "takes an agent hang knows: absent, fake, second") {
		t.Errorf("unknown agent: %q", m.message)
	}
	cmdline(m, "set agent absent")
	cmdline(m, "agent")
	if m.agent != nil || !strings.Contains(m.message, "absent is not installed") {
		t.Errorf("absent agent: %q", m.message)
	}

	// The option picks the agent :agent starts.
	cmdline(m, "set agent second")
	d.press(": " + keysOfText("agent") + " enter")
	d.until("the second agent", func() bool { return m.agent != nil && m.agent.sess != nil })
	if m.agent.cfg.Name != "second" || !strings.Contains(pane(), "Starting second") {
		t.Errorf("started %q:\n%s", m.agent.cfg.Name, pane())
	}

	// :agent-pick lists the installed ones and starts the one picked in
	// place of the one running; the transcript goes on.
	d.press(": " + keysOfText("agent-pick") + " enter")
	if m.picker == nil || m.picker.Len() != 2 {
		t.Fatalf("picker %v", m.picker)
	}
	d.press("enter")
	d.until("the first agent", func() bool { return m.agent != nil && m.agent.sess != nil })
	if m.agent.cfg.Name != "fake" || m.agentName != "fake" || !strings.Contains(pane(), "Starting second") || !strings.Contains(pane(), "Stopped.\nStarting fake") {
		t.Errorf("picked %q, option %q:\n%s", m.agent.cfg.Name, m.agentName, pane())
	}
}

func TestConfigAgents(t *testing.T) {
	fake := agenttest.Config()
	// The config replaces the built-in fake by name (keeping its
	// environment, which makes the test binary the fake agent), adds one
	// and chooses it.
	dir := configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Agent("fake", [%q, "-test.run=^$", "-test.v=false"]),
		hang.Agent("mine", ["hang-test-no-such-agent"]),
		hang.Options(["agent": "fake"]),
	])
}
`, fake.Command[0]))
	m := sized(New("test.txt", "x", Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second, Agents: []agent.Config{fake}}), 100, 30)
	defer m.Close()
	if m.configErr != nil {
		t.Fatal(m.configErr)
	}
	if len(m.agents) != 2 || m.agents[0].Name != "fake" || m.agents[1].Name != "mine" || m.agentName != "fake" || len(m.agents[0].Command) != 3 {
		t.Fatalf("agents %+v, chosen %q", m.agents, m.agentName)
	}
	d := drive(t, m)
	d.press(": " + keysOfText("agent hi") + " enter")
	d.until("the reply", func() bool { return m.agent != nil && strings.Contains(m.agent.b.ed.Text().String(), "You said: hi") })
}

func TestAgentSignIn(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.SignedOut()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }

	// esc signs in nowhere.
	d.press(": " + keysOfText("agent hi") + " enter")
	d.until("the sign-in question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	if !strings.Contains(m.message, "fake wants you to sign in") || m.picker.Len() != 2 {
		t.Errorf("question %q", m.message)
	}
	d.press("esc")
	d.until("the agent stops", func() bool { return m.agent == nil })
	if !strings.Contains(m.message, "Not signed in") {
		t.Errorf("message %q", m.message)
	}

	// Signing in through the agent opens the session and sends the prompt.
	d.press(": " + keysOfText("agent hi") + " enter")
	d.until("the sign-in question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	d.press("enter")
	d.until("the reply", func() bool { return m.agent != nil && strings.Contains(pane(), "You said: hi") })
	if !strings.Contains(pane(), "Signing in: Log in") {
		t.Errorf("transcript:\n%s", pane())
	}
	d.press(": " + keysOfText("agent-stop") + " enter")

	// A terminal's method runs the agent so in a terminal.
	d.press(": " + keysOfText("agent") + " enter")
	d.until("the sign-in question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	d.press("down enter")
	d.until("the terminal", func() bool { return m.b.term != nil })
	if m.agent != nil || !strings.HasSuffix(m.b.term.command, " --login") {
		t.Errorf("agent %v, terminal %q", m.agent, m.b.term.command)
	}
}

func TestAgentSelection(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree\n"})
	path := filepath.Join(dir, "a.txt")
	m, err := Open([]string{path}, Options{Root: dir, Agents: []agent.Config{agenttest.Config()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 100, 30)
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	uri := "file://" + filepath.ToSlash(path)

	// Nothing selected: the whole file goes.
	d.press(": " + keysOfText("agent-selection explain") + " enter")
	d.until("the end of the turn", func() bool {
		return m.agent != nil && strings.Contains(pane(), "You said: explain") && !m.agent.working
	})
	if !strings.Contains(pane(), "with "+uri+` "one\ntwo\nthree\n"`) || !strings.Contains(pane(), "  with "+displayPath(path)+"\n") {
		t.Errorf("whole file:\n%s", pane())
	}
	d.until("the end of the turn", func() bool { return !m.agent.working })

	// The selected lines go, and without a prompt they wait for the next.
	d.press("ctrl+w k j x x")
	d.press(": " + keysOfText("agent-selection") + " enter")
	if !strings.Contains(m.message, "The next prompt goes with "+displayPath(path)+", lines 2 to 3") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent why") + " enter")
	d.until("the end of the turn", func() bool { return strings.Contains(pane(), "You said: why") && !m.agent.working })
	if !strings.Contains(pane(), "with "+uri+`#L2-3 "two\nthree\n"`) {
		t.Errorf("selection:\n%s", pane())
	}
	d.until("the end of the turn", func() bool { return !m.agent.working })
	d.press(": " + keysOfText("agent again") + " enter")
	d.until("the reply", func() bool { return strings.Contains(pane(), "You said: again") })
	if strings.Count(pane(), "#L2-3") != 1 {
		t.Errorf("the selection went twice:\n%s", pane())
	}
}

func TestAgentKeys(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\n"})
	path := filepath.Join(dir, "a.txt")
	m, err := Open([]string{path}, Options{Root: dir, Agents: []agent.Config{agenttest.Config()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 100, 30)
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }

	// space i s writes a prompt that takes the selection along.
	d.press("x space i s")
	if _, got, _ := m.b.ed.Prompt(); got != "agent-selection " {
		t.Fatalf("command line %q", got)
	}
	d.press(keysOfText("explain") + " enter")
	d.until("the reply", func() bool { return m.agent != nil && strings.Contains(pane(), `#L1-1 "one\n"`) && !m.agent.working })

	// space i i writes a plain prompt; space i q stops the agent.
	d.press("space i i " + keysOfText("plain") + " enter")
	d.until("the reply", func() bool { return strings.Contains(pane(), "You said: plain") && !m.agent.working })
	d.press("space i q")
	if m.agent != nil {
		t.Errorf("space i q left the agent running")
	}
}

func TestAgentModes(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	cmdline(m, "agent-mode")
	if !strings.Contains(m.message, "no agent is running") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent") + " enter")
	d.until("the agent", func() bool { return m.agent != nil && m.agent.sess != nil })
	if !strings.Contains(pane(), "Mode: Default; :agent-mode changes it.") {
		t.Errorf("transcript:\n%s", pane())
	}

	// By name, and a wrong one.
	d.press(": " + keysOfText("agent-mode plna") + " enter")
	if !strings.Contains(m.message, `has no mode "plna"`) || !strings.Contains(m.message, "plan") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent-mode Plan") + " enter")
	d.until("the mode", func() bool { return strings.Contains(pane(), "\nMode: Plan\n") })
	d.press(": " + keysOfText("agent mode?") + " enter")
	d.until("the agent's mode", func() bool { return strings.Contains(pane(), "mode: plan") && !m.agent.working })

	// space i m picks one.
	d.press("space i m")
	if m.picker == nil || m.picker.Len() != 2 {
		t.Fatalf("picker %v", m.picker)
	}
	d.press("enter") // Default
	d.until("the mode", func() bool { _, cur := m.agent.sess.Modes(); return cur == "default" })

	// The agent changes it by itself.
	d.press(": " + keysOfText("agent switch plan") + " enter")
	d.until("the change", func() bool { return strings.Count(pane(), "\nMode: Plan\n") == 2 && !m.agent.working })
}

func TestAgentCommandEnd(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	d.press(": " + keysOfText("agent test") + " enter")
	d.until("the end", func() bool { return m.agent != nil && strings.Contains(pane(), "tested") && !m.agent.working })
	// The command's line, then the last line of its output.
	if !strings.Contains(pane(), "✓ go test ./...\n  FAIL    pkg/b    0.2s\n") || strings.Contains(pane(), "⚙ sleep") {
		t.Errorf("transcript:\n%s", pane())
	}
}

func TestLastOutputLine(t *testing.T) {
	for in, want := range map[string]string{"": "", "a\nb\n\n": "b", "x\n\tindented  \n": "indented", strings.Repeat("é", 300): strings.Repeat("é", 200) + "…"} {
		if got := lastOutputLine(in); got != want {
			t.Errorf("lastOutputLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAgentCommands(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	cmdline(m, "agent-commands")
	if !strings.Contains(m.message, "no agent is running") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent") + " enter")
	d.until("its commands", func() bool { return m.agent != nil && m.agent.sess != nil && len(m.agent.sess.Commands()) == 2 })

	// Completion after :agent /.
	if start, got := m.completeCommandLine(":", "agent /re"); start != 6 || strings.Join(got, " ") != "/review" {
		t.Errorf("completion %d %v", start, got)
	}
	if _, got := m.completeCommandLine(":", "agent-selection /"); strings.Join(got, " ") != "/review /explain" {
		t.Errorf("completion %v", got)
	}
	if _, got := m.completeCommandLine(":", "agent fix /re"); len(got) != 0 {
		t.Errorf("completion of a later word %v", got)
	}

	// space i / lists them; picking one starts the prompt.
	d.press("space i /")
	if m.picker == nil || m.picker.Len() != 2 || !strings.Contains(strings.Join(m.picker.Matches(), "|"), "/explain <what to explain>  Explain code") {
		t.Fatalf("picker %v", m.picker)
	}
	d.press("down enter")
	if _, input, open := m.b.ed.Prompt(); !open || input != "agent /explain " {
		t.Errorf("prompt %q %v", input, open)
	}
}

func TestPickerQueryCursor(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{}), 80, 20)
	d := drive(t, m)
	d.press("space ?") // the command picker
	if m.picker == nil {
		t.Fatal("no picker")
	}
	d.press("w r t left left i")
	if q := m.picker.Query(); q != "wirt" {
		t.Errorf("query %q", q)
	}
}

func TestAgentGetsHangAsMCPServer(t *testing.T) {
	sock := mcpSocket(t)
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}, MCPSocket: sock, Self: "/usr/bin/hang"}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	d.run(m.Init())
	d.until("the socket", func() bool { return m.mcp != nil })
	d.press(": " + keysOfText("agent mcp?") + " enter")
	pane := func() string { return m.agent.b.ed.Text().String() }
	d.until("the answer", func() bool {
		return m.agent != nil && m.agent.b != nil && strings.Contains(pane(), "mcp: ") && !m.agent.working
	})
	if !strings.Contains(pane(), "mcp: hang: /usr/bin/hang mcp "+MCPSocketEnv+"="+sock) {
		t.Errorf("transcript:\n%s", pane())
	}
}

func TestAgentSessions(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	cmdline(m, "agent-sessions")
	if !strings.Contains(m.message, "no agent is running") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent") + " enter")
	d.until("the agent", func() bool { return m.agent != nil && m.agent.sess != nil })

	// space i h lists the earlier sessions, the newest first, without
	// the open one.
	d.press("space i h")
	d.until("the sessions", func() bool { return m.picker != nil && m.pickerKind == "agent-sessions" })
	got := strings.Join(m.picker.Matches(), "|")
	if m.picker.Len() != 2 || !strings.Contains(got, "Fixing the parser") || strings.Index(got, "Fixing") > strings.Index(got, "Older work") {
		t.Fatalf("picker %q", got)
	}
	d.press("enter")
	d.until("the conversation", func() bool { return strings.Contains(pane(), "It skips the last token.") && !m.agent.working })
	if !strings.Contains(pane(), "── Fixing the parser ──\n\n› why does the parser fail?\nIt skips the last token.") {
		t.Errorf("transcript:\n%s", pane())
	}
	if !strings.Contains(m.message, "continues Fixing the parser") {
		t.Errorf("message %q", m.message)
	}
	// Prompts go on in it.
	d.press(": " + keysOfText("agent and now?") + " enter")
	d.until("the answer", func() bool { return strings.Contains(pane(), "You said: and now?") })
}

func TestAgentSettings(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	cmdline(m, "agent-set")
	if !strings.Contains(m.message, "no agent is running") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent") + " enter")
	d.until("the agent", func() bool { return m.agent != nil && m.agent.sess != nil })

	// Completion of settings, then of a setting's values.
	if _, got := m.completeCommandLine(":", "agent-set m"); strings.Join(got, " ") != "model" {
		t.Errorf("settings %v", got)
	}
	if start, got := m.completeCommandLine(":", "agent-set model l"); start != 16 || strings.Join(got, " ") != "large" {
		t.Errorf("values %d %v", start, got)
	}
	if _, got := m.completeCommandLine(":", "agent-set fast "); strings.Join(got, " ") != "true false" {
		t.Errorf("on/off values %v", got)
	}

	// By name, and wrong ones.
	d.press(": " + keysOfText("agent-set modle large") + " enter")
	if !strings.Contains(m.message, `no setting "modle"`) || !strings.Contains(m.message, "model") {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent-set model huge") + " enter")
	if !strings.Contains(m.message, `Model has no value "huge"`) {
		t.Errorf("message %q", m.message)
	}
	d.press(": " + keysOfText("agent-set Model Large") + " enter")
	d.until("the change", func() bool { return strings.Contains(pane(), "\nModel: Large\n") })

	// space i , picks the setting, then its value.
	d.press("space i ,")
	if m.picker == nil || m.pickerKind != "agent_settings" || !strings.Contains(strings.Join(m.picker.Matches(), "|"), "Model: Large") {
		t.Fatalf("picker %v", m.picker)
	}
	d.press("down enter") // Fast
	if m.picker == nil || m.pickerKind != "agent_values" || !strings.Contains(strings.Join(m.picker.Matches(), "|"), "off (current)") {
		t.Fatalf("values %v", m.picker)
	}
	d.press("enter") // on
	d.until("fast", func() bool { return strings.Contains(pane(), "\nFast: on\n") })
	d.press(": " + keysOfText("agent settings?") + " enter")
	d.until("the agent's settings", func() bool { return strings.Contains(pane(), "model large, fast true") })
}

func TestAgentUsageAndNotices(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	d.press(": " + keysOfText("agent usage") + " enter")
	d.until("the end", func() bool { return m.agent != nil && strings.Contains(pane(), "counted") && !m.agent.working })
	if !strings.Contains(pane(), "\n! Compacting soon: the context is nearly full\n") {
		t.Errorf("transcript:\n%s", pane())
	}
	if !strings.HasSuffix(m.message, "is done (12% of its context, $0.05 so far)") {
		t.Errorf("message %q", m.message)
	}
}

func TestAgentPlans(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	d.press(": " + keysOfText("agent plans") + " enter")
	d.until("the end", func() bool { return m.agent != nil && strings.Contains(pane(), "planned") && !m.agent.working })
	// The checklist ticked off is one block; the Markdown plan follows.
	if strings.Count(pane(), "Plan:") != 2 || !strings.Contains(pane(), "\nPlan:\n  ☑ read\n  ☐ write\nPlan:\n## Steps\n1. Read\nplanned") {
		t.Errorf("transcript:\n%s", pane())
	}
}

func TestAgentAsks(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{Agents: []agent.Config{agenttest.Config()}}), 100, 30)
	defer m.Close()
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }
	defer func() {
		if t.Failed() && m.agent != nil {
			t.Logf("pane:\n%s", pane())
		}
	}()
	d.press(": " + keysOfText("agent ask") + " enter")
	d.until("the first question", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	if got := strings.Join(m.picker.Matches(), "|"); got != "Redis|In memory|Other…|Skip" || !strings.Contains(m.message, "(Cache): Which cache?") {
		t.Fatalf("choices %q, message %q", got, m.message)
	}
	// Other…, then the typed answer.
	d.press("down down enter")
	d.until("the typed answer", func() bool { return m.picker != nil && m.picker.FreeText })
	d.press(keysOfText("Postgres") + " enter")
	d.until("the checks", func() bool { return m.picker != nil && m.picker.Checkable })
	d.press("tab down tab enter")
	d.until("the answers", func() bool { return strings.Contains(pane(), "answers ") && !m.agent.working })
	if !strings.Contains(pane(), `answers {"question_0_custom":"Postgres","question_1":["vet","test"]}`) || !strings.Contains(pane(), "→ Cache: Postgres; Checks: vet, test") {
		t.Errorf("transcript:\n%s", pane())
	}
	// Closing a question declines the form.
	d.press("space i i " + keysOfText("ask") + " enter")
	d.until("the question again", func() bool { return m.picker != nil && m.pickerKind == "ask" })
	d.press("esc")
	d.until("declined", func() bool { return strings.Contains(pane(), "\ndeclined") && !m.agent.working })
	if !strings.Contains(pane(), "→ declined") {
		t.Errorf("transcript:\n%s", pane())
	}
}

// Typed answers to a form: numbers are parsed, a wrong one or an empty
// required one is asked again with a note, and an optional one left
// empty is skipped.
func TestAgentFormTypedAnswers(t *testing.T) {
	st := &agentState{sess: &agent.Session{Agent: "fake"}, msgs: make(chan tea.Msg), done: make(chan struct{})}
	defer close(st.done)
	form := agent.Form{Message: "Settings", Fields: []agent.Field{
		{Key: "ratio", Title: "Ratio", Kind: "number", Required: true},
		{Key: "count", Title: "Count", Kind: "integer"},
		{Key: "note", Title: "Note", Kind: "text"},
	}}
	type result struct {
		answers map[string]any
		said    string
		ok      bool
	}
	done := make(chan result, 1)
	go func() {
		a, s, ok := askForm(st, form)
		done <- result{a, s, ok}
	}()
	var titles []string
	for _, typed := range []string{"abc", "", "2.5", "1.5", "42", ""} {
		q := (<-st.msgs).(agentQuestion).q
		if !q.freeText {
			t.Fatalf("question %q is not typed", q.title)
		}
		titles = append(titles, q.title)
		q.answers <- askAnswer{choice: -1, text: typed}
	}
	r := <-done
	if !r.ok || r.answers["ratio"] != 2.5 || r.answers["count"] != int64(42) || len(r.answers) != 2 {
		t.Errorf("answers %v (%v)", r.answers, r.ok)
	}
	if r.said != "Ratio: 2.5; Count: 42; Note: skipped" {
		t.Errorf("said %q", r.said)
	}
	for i, want := range []string{"enter)", "abc is no number", "an answer is needed", "enter alone skips", "1.5 is no whole number", "enter alone skips"} {
		if !strings.Contains(titles[i], want) {
			t.Errorf("question %d: %q, want %q in it", i, titles[i], want)
		}
	}
}

func TestAgentCrash(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "saved\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir, Agents: []agent.Config{agenttest.Config()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 100, 30)
	d := drive(t, m)
	pane := func() string { return m.agent.b.ed.Text().String() }

	d.press(": " + keysOfText("agent die") + " enter")
	d.until("the end of the turn", func() bool {
		return m.agent != nil && m.agent.sess != nil && !m.agent.working && strings.Contains(pane(), "✗")
	})
	want := "fake-agent 1.0 stopped (exit status 3) while prompt: fake agent: out of memory; the next prompt starts it again"
	if !strings.Contains(m.message, want) || !strings.Contains(pane(), want) {
		t.Errorf("message %q\n%s", m.message, pane())
	}

	// The next prompt starts the agent again and goes to it.
	d.press(": " + keysOfText("agent again") + " enter")
	d.until("the reply", func() bool { return strings.Contains(pane(), "You said: again") })
	if !strings.Contains(pane(), "about to go") {
		t.Errorf("the transcript before the crash is kept:\n%s", pane())
	}
}

// An agent writing a file open in a buffer changes only what differs, so
// the cursor elsewhere in the buffer stays on its text.
func TestAgentWriteKeepsTheCursor(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree\nfour\n"})
	path := filepath.Join(dir, "a.txt")
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 10)
	press(m, "j j") // on "three"
	if err := m.agentWriteFile(path, "ONE\ntwo\nthree\nfour\nfive\n"); err != nil {
		t.Fatal(err)
	}
	ed := m.b.ed
	if got := ed.Text().String(); got != "ONE\ntwo\nthree\nfour\nfive\n" {
		t.Fatalf("text %q", got)
	}
	if line := ed.Text().ByteToLine(ed.Selection().PrimaryRange().Head); line != 2 {
		t.Errorf("the cursor moved to line %d", line+1)
	}
	if m.b.ed.Modified(m.b.saved) {
		t.Errorf("the buffer is modified after the write")
	}
}
