package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/text"
)

// agentTitle is the title of the agent's pane.
const agentTitle = "[agent]"

// agentState is the running agent: its session, its pane, and what has
// been typed there for the next prompt.
type agentState struct {
	cfg      agent.Config
	sess     *agent.Session
	b        *buffer
	starting bool
	// queued is a prompt given while the agent starts, sent once it runs.
	queued string
	typed  string
	// last is what the transcript ended with: "you", "agent", "thought",
	// "tool" or "", to know when a new paragraph starts.
	last  string
	tools map[string]agent.ToolCall
	// msgs carries the session's events and the agent's requests for
	// files and permissions to the update loop; done closes when the
	// agent is stopped, so nothing waits on msgs any more.
	msgs chan tea.Msg
	done chan struct{}
}

type (
	agentStarted struct {
		st   *agentState
		sess *agent.Session
		err  error
	}
	// agentEventMsg is an event of the session.
	agentEventMsg struct {
		st *agentState
		e  agent.Event
	}
	// agentRead asks for a file's text, unsaved changes included.
	agentRead struct {
		st          *agentState
		path        string
		line, limit int
		reply       chan agentReply
	}
	// agentWrite asks to replace a file's text.
	agentWrite struct {
		st    *agentState
		path  string
		text  string
		reply chan agentReply
	}
	agentReply struct {
		text string
		err  error
	}
)

// agentHost answers the agent through the update loop, so it reads and
// changes buffers only there.
type agentHost struct{ st *agentState }

func (h agentHost) ask(ctx context.Context, msg tea.Msg, reply chan agentReply) (string, error) {
	select {
	case h.st.msgs <- msg:
	case <-ctx.Done():
		return "", ctx.Err()
	case <-h.st.done:
		return "", errors.New("hang stopped the agent")
	}
	select {
	case r := <-reply:
		return r.text, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	case <-h.st.done:
		return "", errors.New("hang stopped the agent")
	}
}

func (h agentHost) ReadFile(path string, line, limit int) (string, error) {
	reply := make(chan agentReply, 1)
	return h.ask(context.Background(), agentRead{h.st, path, line, limit, reply}, reply)
}

func (h agentHost) WriteFile(ctx context.Context, path, text string) error {
	reply := make(chan agentReply, 1)
	_, err := h.ask(ctx, agentWrite{h.st, path, text, reply}, reply)
	return err
}

// Permission declines for now: hang has no way to ask yet, so the agent
// is told the user chose nothing.
func (h agentHost) Permission(ctx context.Context, tool string, options []agent.Option) (string, bool) {
	return "", false
}

// agents are the agents hang knows that are installed.
func (m *Model) installedAgents() []agent.Config {
	var out []agent.Config
	for _, a := range m.opts.Agents {
		if a.Installed() {
			out = append(out, a)
		}
	}
	return out
}

// agentCommand is :agent [prompt]: it shows the agent's pane, starting
// the agent first if none runs, and sends the prompt if one is given.
func (m *Model) agentCommand(prompt string) tea.Cmd {
	st := m.agent
	if st == nil {
		agents := m.installedAgents()
		if len(agents) == 0 {
			m.fail("no agent is installed; hang config health lists the agents hang knows")
			return nil
		}
		st = &agentState{cfg: agents[0], starting: true, tools: map[string]agent.ToolCall{}, msgs: make(chan tea.Msg, 64), done: make(chan struct{})}
		m.agent = st
		st.b = m.panelBuffer(strings.Trim(agentTitle, "[]"), "")
		m.agentAppend(st, "Starting "+st.cfg.Name+"…\n", "")
		st.queued = prompt
		m.message = "Starting " + st.cfg.Name
		dir := m.opts.Root
		if dir == "" {
			dir, _ = os.Getwd()
		}
		dir, _ = filepath.Abs(dir)
		cfg := st.cfg
		return func() tea.Msg {
			sess, err := agent.Start(context.Background(), cfg, dir, agentHost{st})
			return agentStarted{st, sess, err}
		}
	}
	if !m.visible(st.b) {
		m.panelBuffer(strings.Trim(agentTitle, "[]"), st.b.ed.Text().String())
	}
	if prompt == "" {
		return nil
	}
	if st.starting {
		st.queued = prompt
		return nil
	}
	return m.agentPrompt(st, prompt)
}

// agentPrompt sends a prompt and shows it in the transcript.
func (m *Model) agentPrompt(st *agentState, prompt string) tea.Cmd {
	if st.sess == nil {
		m.fail("the agent is not running; :agent starts it")
		return nil
	}
	if err := st.sess.Prompt(prompt); err != nil {
		m.fail(err.Error())
		return nil
	}
	m.agentAppend(st, "› "+prompt+"\n", "you")
	m.message = st.sess.Agent + " is working; :agent-cancel stops it"
	return nil
}

// listen waits for the next event or request of the agent.
func (st *agentState) listen() tea.Cmd {
	return func() tea.Msg { return <-st.msgs }
}

// agentStartedMsg takes the started session, or says why it failed.
func (m *Model) agentStartedMsg(msg agentStarted) tea.Cmd {
	st := msg.st
	if st != m.agent {
		if msg.sess != nil {
			msg.sess.Close()
		}
		return nil
	}
	st.starting = false
	if msg.err != nil {
		m.agent = nil
		close(st.done)
		m.agentAppend(st, msg.err.Error()+"\n", "")
		m.fail(msg.err.Error())
		return nil
	}
	st.sess = msg.sess
	go func() {
		for {
			select {
			case e := <-msg.sess.Events():
				select {
				case st.msgs <- agentEventMsg{st, e}:
				case <-st.done:
					return
				}
			case <-st.done:
				return
			}
		}
	}()
	m.agentAppend(st, st.sess.Agent+" is ready. Type a prompt here in insert mode, or :agent prompt.\n", "")
	m.message = st.sess.Agent + " is ready"
	var cmd tea.Cmd
	if st.queued != "" {
		cmd = m.agentPrompt(st, st.queued)
		st.queued = ""
	}
	return tea.Batch(cmd, st.listen())
}

// agentMsg handles the agent's events and requests, then listens on.
func (m *Model) agentMsg(msg tea.Msg) tea.Cmd {
	var st *agentState
	switch msg := msg.(type) {
	case agentEventMsg:
		st = msg.st
		if st == m.agent {
			m.agentEvent(st, msg.e)
		}
	case agentRead:
		st = msg.st
		text, err := m.agentReadFile(msg.path, msg.line, msg.limit)
		msg.reply <- agentReply{text, err}
	case agentWrite:
		st = msg.st
		msg.reply <- agentReply{err: m.agentWriteFile(msg.path, msg.text)}
	}
	if st != m.agent {
		return nil // a stopped agent's last words
	}
	return st.listen()
}

// agentEvent writes an event into the transcript.
func (m *Model) agentEvent(st *agentState, e agent.Event) {
	switch e := e.(type) {
	case agent.Text:
		kind := "agent"
		if e.Thought {
			kind = "thought"
		}
		s := e.Text
		if st.last != kind {
			s = "\n" + s
			if kind == "thought" {
				s = "\n∴ " + e.Text
			}
		}
		m.agentAppend(st, s, kind)
	case agent.ToolCall:
		old := st.tools[e.ID]
		if e.Title == "" {
			e.Title = old.Title
		}
		if e.Kind == "" {
			e.Kind = old.Kind
		}
		if e.Status == "" {
			e.Status = old.Status
		}
		st.tools[e.ID] = e
		// A line when a tool call starts and when it ends; updates
		// between (a title made precise, progress) would only repeat it.
		switch {
		case old.ID == "":
			m.agentAppend(st, "\n⚙ "+e.Title, "tool")
		case (e.Status == "completed" || e.Status == "failed") && old.Status != e.Status:
			mark := "✓"
			if e.Status == "failed" {
				mark = "✗"
			}
			m.agentAppend(st, "\n"+mark+" "+e.Title, "tool")
		}
	case agent.Plan:
		var sb strings.Builder
		sb.WriteString("\nPlan:")
		for _, p := range e.Entries {
			mark := "☐"
			switch p.Status {
			case "in_progress":
				mark = "◐"
			case "completed":
				mark = "☑"
			}
			sb.WriteString("\n  " + mark + " " + p.Content)
		}
		m.agentAppend(st, sb.String(), "plan")
	case agent.Done:
		end := ""
		switch {
		case e.Err != nil:
			end = "✗ " + e.Err.Error()
			m.fail(e.Err.Error())
		case e.Reason == "end_turn":
			m.message = st.sess.Agent + " is done"
		default:
			end = "(" + strings.ReplaceAll(e.Reason, "_", " ") + ")"
			m.message = st.sess.Agent + " stopped: " + strings.ReplaceAll(e.Reason, "_", " ")
		}
		if end != "" {
			end = "\n" + end
		}
		m.agentAppend(st, end+"\n\n", "")
	}
}

// agentAppend adds s to the transcript, before what is being typed.
func (m *Model) agentAppend(st *agentState, s, kind string) {
	if st.b == nil || m.bufferIndex(st.b) < 0 {
		st.b = m.panelBuffer(strings.Trim(agentTitle, "[]"), "")
	}
	b := st.b
	if st.typed != "" {
		end := b.ed.Text().Len()
		start := end - len(st.typed) - len("› ")
		writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: start, To: end}}) })
	}
	if kind != "" {
		st.last = kind
	} else {
		st.last = ""
	}
	m.appendOutput(b, s)
	if st.typed != "" {
		m.appendOutput(b, "› "+st.typed)
	}
}

// agentReadFile is a file's text as the agent should see it: an open
// buffer's, unsaved changes included, else the file's.
func (m *Model) agentReadFile(path string, line, limit int) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("the path %s is not absolute", path)
	}
	var s string
	if b := m.bufferOf(path); b != nil {
		s = b.ed.Text().String()
	} else {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		s = string(data)
	}
	if line > 1 || limit > 0 {
		lines := strings.SplitAfter(s, "\n")
		from := min(max(line-1, 0), len(lines))
		to := len(lines)
		if limit > 0 {
			to = min(from+limit, to)
		}
		s = strings.Join(lines[from:to], "")
	}
	return s, nil
}

// agentWriteFile writes what the agent wrote: into the open buffer, as an
// undoable change, and to the file.
func (m *Model) agentWriteFile(path, s string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("the path %s is not absolute", path)
	}
	if b := m.bufferOf(path); b != nil {
		b.ed.Commit()
		if err := b.ed.ApplyEdits([]text.Edit{{From: 0, To: b.ed.Text().Len(), Text: s}}); err != nil {
			return err
		}
		b.ed.Commit()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		return err
	}
	if b := m.bufferOf(path); b != nil {
		b.saved = b.ed.Revision()
	}
	return nil
}

// agentInputKey types a key of insert mode in the agent's pane into the
// next prompt: characters show at the end after "› ", backspace takes
// one back, enter sends the prompt. false when the editor should have
// the key.
func (m *Model) agentInputKey(k string) bool {
	st := m.agent
	if k == "esc" || st == nil {
		return false
	}
	switch k {
	case "enter":
		if strings.TrimSpace(st.typed) == "" {
			return true
		}
		prompt := st.typed
		m.agentClearTyped(st)
		if st.starting {
			st.queued = prompt
			return true
		}
		m.agentPrompt(st, prompt)
	case "backspace":
		if st.typed == "" {
			return true
		}
		_, n := utf8.DecodeLastRuneInString(st.typed)
		m.agentType(st, st.typed[:len(st.typed)-n])
	default:
		s := k
		switch {
		case k == "space":
			s = " "
		case utf8.RuneCountInString(k) != 1:
			return true
		}
		m.agentType(st, st.typed+s)
	}
	return true
}

// agentType replaces what is typed at the end of the pane.
func (m *Model) agentType(st *agentState, typed string) {
	b := st.b
	end := b.ed.Text().Len()
	from := end
	if st.typed != "" {
		from = end - len(st.typed) - len("› ")
	}
	show := ""
	if typed != "" {
		show = "› " + typed
	}
	writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: from, To: end, Text: show}}) })
	b.ed.Commit()
	b.saved = b.ed.Revision()
	st.typed = typed
	m.toEnd(b)
}

func (m *Model) agentClearTyped(st *agentState) { m.agentType(st, "") }

// agentCancel is :agent-cancel: it asks the agent to stop the prompt.
func (m *Model) agentCancel() {
	if m.agent == nil || m.agent.sess == nil || !m.agent.sess.Working() {
		m.fail("the agent is not working on a prompt")
		return
	}
	m.agent.sess.Cancel()
	m.message = "Cancelling"
}

// stopAgent is :agent-stop: it stops the agent; its pane stays.
func (m *Model) stopAgent(report bool) {
	st := m.agent
	if st == nil {
		if report {
			m.fail("no agent is running")
		}
		return
	}
	m.agent = nil
	close(st.done)
	if st.sess != nil {
		st.sess.Close()
	}
	if report {
		m.agentAppend(st, "\nStopped.\n", "")
		m.message = "Stopped the agent"
	}
}

// DefaultAgents are the agents hang knows, used when installed: Claude
// Code through its ACP adapter (npm install -g
// @agentclientprotocol/claude-agent-acp), signed in as Claude Code is.
func DefaultAgents() []agent.Config {
	return []agent.Config{
		{Name: "claude", Command: []string{"claude-agent-acp"}},
	}
}
