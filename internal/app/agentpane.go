package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/diff"
	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/editorconfig"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
	"github.com/hang-editor/hang/internal/ui/picker"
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
	// files are text given for the next prompt, from :agent-selection.
	files []agent.Resource
	// working is from a prompt sent until its Done is shown: the
	// session's own Working ends when the agent answers, which may be
	// before its last events are shown.
	working bool
	typed   string
	// last is what the transcript ended with: "you", "agent", "thought",
	// "tool" or "", to know when a new paragraph starts.
	last  string
	tools map[string]agent.ToolCall
	// toolLine is where the last tool call's line is, while nothing came
	// after it, to be rewritten in place as the call goes on.
	toolLine struct {
		id       string
		from, to int
		line     string // without the time it has been running
	}
	// started is when each tool call started; ticking, whether a tick
	// to show the time of the running one is on its way.
	started map[string]time.Time
	// loading is the title of the earlier session being loaded.
	loading string
	// usage is how much of its context the session uses, as the agent
	// said last.
	usage agent.Usage
	// planBlock is where the last plan is in the transcript, rewritten
	// while nothing came after it.
	planBlock planBlock
	ticking   bool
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
	// agentPermission asks the user to choose an option.
	agentPermission struct {
		st    *agentState
		p     agent.Permission
		reply chan int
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

// Permission asks the user, in a picker of the options that previews
// the changes asked for.
func (h agentHost) Permission(ctx context.Context, p agent.Permission) (string, bool) {
	reply := make(chan int, 1)
	select {
	case h.st.msgs <- agentPermission{h.st, p, reply}:
	case <-ctx.Done():
		return "", false
	case <-h.st.done:
		return "", false
	}
	select {
	case i := <-reply:
		if i < 0 || i >= len(p.Options) {
			return "", false
		}
		return p.Options[i].ID, true
	case <-ctx.Done():
		return "", false
	case <-h.st.done:
		return "", false
	}
}

// agents are the agents hang knows that are installed.
func (m *Model) installedAgents() []agent.Config {
	var out []agent.Config
	for _, a := range m.agents {
		if a.Installed() {
			out = append(out, a)
		}
	}
	return out
}

// agentCommand is :agent [prompt]: it shows the agent's pane, starting
// the agent first if none runs, and sends the prompt if one is given.
func (m *Model) agentCommand(prompt string) tea.Cmd {
	if m.agent == nil {
		cfg, ok := m.chosenAgent()
		if !ok {
			return nil
		}
		return m.startAgent(cfg, prompt)
	}
	st := m.agent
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
	if st.sess != nil && st.sess.Ended() { // it crashed: a new one takes the prompt
		cfg := st.cfg
		m.stopAgent(false)
		return m.startAgent(cfg, prompt)
	}
	return m.agentPrompt(st, prompt)
}

// chosenAgent is the agent :agent starts: the agent option's, else the
// first one installed.
func (m *Model) chosenAgent() (agent.Config, bool) {
	if m.agentName != "" {
		for _, a := range m.agents {
			if a.Name == m.agentName {
				if !a.Installed() {
					m.fail(a.Name + " is not installed: " + a.Command[0] + " is missing; :agent-pick picks another")
					return a, false
				}
				return a, true
			}
		}
	}
	agents := m.installedAgents()
	if len(agents) == 0 {
		m.fail("no agent is installed; hang config health lists the agents hang knows")
		return agent.Config{}, false
	}
	return agents[0], true
}

// agentPicker is :agent-pick: it lists the installed agents; the one
// picked becomes the agent option's and starts, in place of one running.
func (m *Model) agentPicker() {
	agents := m.installedAgents()
	if len(agents) == 0 {
		m.fail("no agent is installed; hang config health lists the agents hang knows")
		return
	}
	m.picker, m.pickerKind = picker.New("Agents"), "agents"
	m.picker.Ordered = true
	items := make([]picker.Item, len(agents))
	for i, a := range agents {
		label := a.Name + "  " + strings.Join(a.Command, " ")
		if m.agent != nil && m.agent.cfg.Name == a.Name {
			label += "  (running)"
		}
		items[i] = picker.Item{Label: label, Value: agentItem(a)}
	}
	m.picker.SetItems(items)
}

// agentItem is an agent in :agent-pick.
type agentItem agent.Config

// pickAgent starts the picked agent, stopping the one running.
func (m *Model) pickAgent(a agent.Config) tea.Cmd {
	m.agentName = a.Name
	if m.agent != nil {
		if m.agent.cfg.Name == a.Name {
			return m.agentCommand("")
		}
		m.stopAgent(true)
	}
	return m.startAgent(a, "")
}

// startAgent starts an agent in hang's working folder, in the agent pane,
// and sends it the prompt once it runs.
func (m *Model) startAgent(cfg agent.Config, prompt string) tea.Cmd {
	st := &agentState{cfg: cfg, starting: true, queued: prompt, tools: map[string]agent.ToolCall{}, msgs: make(chan tea.Msg, 64), done: make(chan struct{})}
	m.agent = st
	// The transcript of an agent before goes on.
	before := ""
	for _, b := range m.bufs {
		if b.panel && b.title == agentTitle {
			before = b.ed.Text().String()
		}
	}
	st.b = m.panelBuffer(strings.Trim(agentTitle, "[]"), before)
	if st.b.lexer == nil { // agents write Markdown
		st.b.lexer = syntax.LexerFor("markdown")
		st.b.lexed = -1
	}
	m.agentAppend(st, "Starting "+cfg.Name+"…\n", "")
	m.message = "Starting " + cfg.Name
	dir := m.opts.Root
	if dir == "" {
		dir, _ = os.Getwd()
	}
	dir, _ = filepath.Abs(dir)
	// The agent reads this hang, unsaved changes and all, through hang
	// mcp pinned to this hang's socket.
	if m.opts.Self != "" && m.mcp != nil {
		cfg.MCP = append(append([]agent.MCPServer{}, cfg.MCP...), agent.MCPServer{Name: "hang", Command: []string{m.opts.Self, "mcp"}, Env: []string{MCPSocketEnv + "=" + m.opts.MCPSocket}})
	}
	return func() tea.Msg {
		sess, err := agent.Start(context.Background(), cfg, dir, agentHost{st})
		return agentStarted{st, sess, err}
	}
}

// agentPrompt sends a prompt and shows it in the transcript.
func (m *Model) agentPrompt(st *agentState, prompt string) tea.Cmd {
	if st.sess == nil {
		m.fail("the agent is not running; :agent starts it")
		return nil
	}
	if st.working {
		st.queued = prompt
		m.message = "The prompt goes when " + st.sess.Agent + " is done; :agent-cancel stops it"
		return nil
	}
	files := st.files
	if err := st.sess.Prompt(prompt, files...); err != nil {
		m.fail(err.Error())
		return nil
	}
	st.files, st.working = nil, true
	m.agentAppend(st, "› "+prompt+"\n", "you")
	for _, f := range files {
		m.agentAppend(st, "  with "+resourceName(f)+"\n", "you")
	}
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
	var need *agent.SignInNeeded
	if errors.As(msg.err, &need) {
		return m.agentSignIn(st, msg.sess, need)
	}
	st.starting = false
	if msg.err != nil {
		if msg.sess != nil {
			msg.sess.Close()
		}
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
	if modes, current := st.sess.Modes(); len(modes) > 1 {
		m.agentAppend(st, "Mode: "+modeName(modes, current)+"; :agent-mode changes it.\n", "")
	}
	m.message = st.sess.Agent + " is ready"
	var cmd tea.Cmd
	if st.queued != "" {
		cmd = m.agentPrompt(st, st.queued)
		st.queued = ""
	}
	return tea.Batch(cmd, st.listen())
}

// agentMsg handles the agent's events and requests, then listens on, and
// highlights what came.
func (m *Model) agentMsg(msg tea.Msg) tea.Cmd {
	cmd := m.agentMsgOf(msg)
	if m.agent == nil {
		return cmd
	}
	return tea.Batch(cmd, m.syncHighlightsOf(m.agent.b))
}

func (m *Model) agentMsgOf(msg tea.Msg) tea.Cmd {
	var st *agentState
	switch msg := msg.(type) {
	case agentEventMsg:
		st = msg.st
		if st == m.agent {
			if cmd := m.agentEvent(st, msg.e); cmd != nil {
				return tea.Batch(cmd, st.listen())
			}
		}
	case agentRead:
		st = msg.st
		text, err := m.agentReadFile(msg.path, msg.line, msg.limit)
		msg.reply <- agentReply{text, err}
	case agentWrite:
		st = msg.st
		msg.reply <- agentReply{err: m.agentWriteFile(msg.path, msg.text)}
	case agentPermission:
		st = msg.st
		if st != m.agent {
			msg.reply <- -1
			return nil
		}
		m.agentAsk(st, msg.p, msg.reply)
	case agentForm:
		st = msg.st
		if st != m.agent {
			msg.reply <- formResult{}
			return nil
		}
		m.agentFormAsk(st, msg.f, msg.reply)
	case agentQuestion:
		st = msg.st
		if st != m.agent {
			msg.q.answers <- askAnswer{choice: -1, closed: true}
			return nil
		}
		m.question(msg.q)
	}
	if st != m.agent {
		return nil // a stopped agent's last words
	}
	return st.listen()
}

// agentEvent writes an event into the transcript.
func (m *Model) agentEvent(st *agentState, e agent.Event) tea.Cmd {
	switch e := e.(type) {
	case agent.Text:
		if e.User { // a loaded session telling its conversation again
			s := e.Text
			if st.last != "you" {
				s = "\n› " + s
			}
			m.agentAppend(st, s, "you")
			return nil
		}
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
		// A tool call has one line, rewritten while it is the last one:
		// ⚙ and the title, which agents make precise as the call goes on
		// (such as the command run), then ✓ or ✗ when it ends.
		done := e.Status == "completed" || e.Status == "failed"
		switch {
		case old.ID == "":
			if st.started == nil {
				st.started = map[string]time.Time{}
			}
			st.started[e.ID] = time.Now()
			m.agentToolLine(st, e.ID, "⚙ "+e.Title)
			return st.tick()
		case done && old.Status != e.Status:
			mark := "✓"
			if e.Status == "failed" {
				mark = "✗"
			}
			line := mark + " " + e.Title
			// A command says how long it took and how it ended: the last
			// line of its output, as a test run's summary.
			if e.Kind == "execute" {
				if took := time.Since(st.started[e.ID]); took >= agentShowTimeAfter {
					line += fmt.Sprintf(" (%ds)", int(took.Seconds()))
				}
				if last := lastOutputLine(e.Output); last != "" {
					line += "\n  " + last
				}
			}
			m.agentToolLine(st, e.ID, line)
			// Agents mostly change files themselves: the buffers catch
			// up now rather than at the next look at the disk.
			if e.Kind != "read" && e.Kind != "search" && e.Kind != "think" && e.Kind != "fetch" {
				return m.checkDisk()
			}
		case !done && e.Title != old.Title:
			m.agentToolLine(st, e.ID, "⚙ "+e.Title)
		}
	case agent.Loaded:
		st.working = false
		title := st.loading
		st.loading = ""
		if e.Err != nil {
			m.agentAppend(st, "\n✗ "+e.Err.Error()+"\n", "")
			m.fail(e.Err.Error())
			return nil
		}
		m.agentAppend(st, "\n\n", "")
		m.message = st.sess.Agent + " continues " + title
	case agent.Usage:
		st.usage = e
	case agent.Notice:
		line := e.Title
		if e.Description != "" {
			line += ": " + e.Description
		}
		mark := "!"
		if e.Severity == "info" {
			mark = "i"
		}
		m.agentAppend(st, "\n"+mark+" "+line+"\n", "")
		if e.Severity == "error" {
			m.fail(st.sess.Agent + ": " + oneLine(line))
		} else {
			m.message = st.sess.Agent + ": " + oneLine(line)
		}
	case agent.ModeChanged:
		modes, _ := st.sess.Modes()
		m.agentAppend(st, "\nMode: "+modeName(modes, e.ID)+"\n", "")
		m.message = st.sess.Agent + " is in the mode " + modeName(modes, e.ID) + " now"
	case agent.Plan:
		var sb strings.Builder
		sb.WriteString("\nPlan:")
		if e.Markdown != "" {
			sb.WriteString("\n" + strings.TrimRight(e.Markdown, "\n"))
		}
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
		m.agentPlan(st, e.ID, sb.String())
	case agent.PlanRemoved:
		if st.planBlock.id == e.ID {
			st.planBlock = planBlock{}
		}
	case agent.Done:
		// What the turn asked and was not answered is moot.
		m.dropQuestions(func(q question) bool {
			if q.agent == st {
				q.reply <- -1
				return true
			}
			return false
		})
		m.agentUnfinished(st)
		end := ""
		switch {
		case e.Err != nil:
			end = "✗ " + e.Err.Error()
			m.fail(e.Err.Error())
		case e.Reason == "end_turn":
			m.message = st.sess.Agent + " is done"
			if u := usageText(st.usage); u != "" {
				m.message += " (" + u + ")"
			}
		default:
			end = "(" + strings.ReplaceAll(e.Reason, "_", " ") + ")"
			m.message = st.sess.Agent + " stopped: " + strings.ReplaceAll(e.Reason, "_", " ")
		}
		if end != "" {
			end = "\n" + end
		}
		m.agentAppend(st, end+"\n\n", "")
		st.working = false
		if st.queued != "" {
			prompt := st.queued
			st.queued = ""
			return m.agentPrompt(st, prompt)
		}
	}
	return nil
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
	s, _, err := m.textOf(path)
	if err != nil {
		return "", err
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
	s = toLineBreak(s, m.lineBreakOf(path))
	if b := m.bufferOf(path); b != nil {
		// Only what differs is replaced, so the cursor, folds and marks
		// elsewhere in the buffer stay where they are.
		b.ed.Commit()
		if old := b.ed.Text().String(); old != s {
			if err := b.ed.ApplyEdits(lineEdits(old, s)); err != nil {
				return err
			}
		}
		b.ed.Commit()
	}
	_, format, err := m.textOf(path) // the file keeps its encoding and line breaks
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, err := format.file(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeFile(path, data, false); err != nil {
		return err
	}
	if b := m.bufferOf(path); b != nil {
		b.saved = b.ed.Revision()
		b.stamp, b.changedElsewhere = stampOf(path), false
	}
	return nil
}

// lineBreakOf is the line break text written to path gets: its buffer's,
// else the one .editorconfig sets, else the file's first one; "\n" for
// a new file.
func (m *Model) lineBreakOf(path string) string {
	if b := m.bufferOf(path); b != nil {
		return b.ed.LineEnding()
	}
	if p, err := editorconfig.For(path); err == nil {
		if nl := lineEnding(p); nl != "" {
			return nl
		}
	}
	if old, _, err := m.fileText(path); err == nil {
		return editor.DetectLineEnding(text.NewRope(old))
	}
	return "\n"
}

// toLineBreak gives all of s's line breaks nl's, "\n" or "\r\n": text an
// agent writes keeps the file's line breaks, not a mix.
func toLineBreak(s, nl string) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if nl == "\r\n" {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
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
	if m.agent == nil || m.agent.sess == nil || !m.agent.working {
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
	m.dropQuestions(func(q question) bool {
		if q.agent == st {
			if q.answers != nil {
				q.answers <- askAnswer{choice: -1, closed: true}
			} else {
				q.reply <- -1
			}
			return true
		}
		return false
	})
	if st.sess != nil {
		st.sess.Close()
	}
	if report {
		m.agentAppend(st, "\nStopped.\n", "")
		m.message = "Stopped the agent"
	}
}

// DefaultAgents are the agents hang knows, used when installed, in
// this order: :agent starts the first one installed unless the agent
// option names another. The commands are those of the ACP registry
// (agentclientprotocol.com), as the agents install them.
func DefaultAgents() []agent.Config {
	return []agent.Config{
		{Name: "claude", Command: []string{"claude-agent-acp"}},
		{Name: "codex", Command: []string{"codex-acp"}},
		{Name: "gemini", Command: []string{"gemini", "--acp"}},
		{Name: "copilot", Command: []string{"copilot", "--acp"}},
		{Name: "gh-copilot", Command: []string{"gh", "copilot", "--acp"}},
		{Name: "opencode", Command: []string{"opencode", "acp"}},
		{Name: "cursor", Command: []string{"cursor-agent", "acp"}},
		{Name: "goose", Command: []string{"goose", "acp"}},
		{Name: "qwen", Command: []string{"qwen", "--acp"}},
		{Name: "kimi", Command: []string{"kimi", "acp"}},
		{Name: "auggie", Command: []string{"auggie", "--acp"}, Env: []string{"AUGMENT_DISABLE_AUTO_UPDATE=1"}},
		{Name: "vibe", Command: []string{"vibe-acp"}},
		{Name: "kiro", Command: []string{"kiro-cli", "acp"}},
		{Name: "junie", Command: []string{"junie", "--acp=true"}},
		{Name: "droid", Command: []string{"droid", "exec", "--output-format", "acp-daemon"}, Env: []string{"DROID_DISABLE_AUTO_UPDATE=true", "FACTORY_DROID_AUTO_UPDATE_ENABLED=false"}},
		{Name: "cline", Command: []string{"cline", "--acp"}},
		{Name: "kilo", Command: []string{"kilo", "acp"}},
		{Name: "amp", Command: []string{"amp-acp"}},
		{Name: "grok", Command: []string{"grok", "agent", "stdio"}},
		{Name: "openhands", Command: []string{"openhands", "acp"}},
	}
}

// agentAsk asks the user to answer the agent's permission request, with
// the changes it would make previewed beside the options.
func (m *Model) agentAsk(st *agentState, p agent.Permission, reply chan int) {
	names := make([]string, len(p.Options))
	for i, o := range p.Options {
		names[i] = o.Name
	}
	answered := make(chan int, 1)
	m.agentAppend(st, "\n? "+p.Tool+": waiting for your answer", "tool")
	m.question(question{title: st.sess.Agent + " asks: " + p.Tool, actions: names, reply: answered, agent: st, perm: &p})
	go func() {
		i := <-answered
		reply <- i
		select {
		case st.msgs <- agentAnswered{st, p, i}:
		case <-st.done:
		}
	}()
}

// agentAnswered notes the user's answer in the transcript.
type agentAnswered struct {
	st *agentState
	p  agent.Permission
	i  int
}

func (m *Model) agentAnsweredMsg(msg agentAnswered) {
	answer := "no answer"
	if msg.i >= 0 && msg.i < len(msg.p.Options) {
		answer = msg.p.Options[msg.i].Name
	}
	m.agentAppend(msg.st, "\n→ "+answer, "tool")
}

// permissionPreview shows what an agent asks to do: the changes to files
// as a diff, else the tool's input.
func permissionPreview(p *agent.Permission) *preview {
	var lines []string
	for _, d := range p.Diffs {
		if len(p.Diffs) > 1 || d.NewFile {
			note := ""
			if d.NewFile {
				note = " (new file)"
			}
			lines = append(lines, "@@ "+displayPath(d.Path)+note)
		}
		lines = append(lines, diffLines(d.Old, d.New)...)
	}
	if len(lines) == 0 {
		input := p.Input
		var v any
		if json.Unmarshal([]byte(input), &v) == nil {
			if b, err := json.MarshalIndent(v, "", "  "); err == nil {
				input = string(b)
			}
		}
		for _, s := range []string{p.Text, input} {
			if s != "" {
				lines = append(lines, strings.Split(strings.ReplaceAll(s, "\t", "    "), "\n")...)
			}
		}
	}
	if len(lines) == 0 {
		return nil
	}
	title := p.Tool
	if len(p.Diffs) == 1 {
		title = displayPath(p.Diffs[0].Path) + " (changes)"
	}
	return &preview{title: title, lines: lines, line: -1, diff: len(p.Diffs) > 0}
}

// diffLines is a unified diff of before and after, with two lines of
// context around changes, as "+", "-" and " " lines.
func diffLines(before, after string) []string {
	a, b := diff.SplitLines(before), diff.SplitLines(after)
	// The empty "line" after a final newline is not shown.
	if len(a) > 0 && a[len(a)-1] == "" {
		a = a[:len(a)-1]
	}
	if len(b) > 0 && b[len(b)-1] == "" {
		b = b[:len(b)-1]
	}
	const context = 2
	var out []string
	line := func(prefix, s string) {
		out = append(out, prefix+strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\t", "    "))
	}
	hunks := diff.CompareLines(a, b)
	shown := 0 // lines of a shown so far
	for i, h := range hunks {
		from := max(h.Before.Start-context, shown)
		if i > 0 && from > shown {
			out = append(out, "@@")
		} else if i == 0 && from > 0 {
			out = append(out, fmt.Sprintf("@@ line %d", h.After.Start-(h.Before.Start-from)+1))
		}
		for l := from; l < h.Before.Start; l++ {
			line(" ", a[l])
		}
		for l := h.Before.Start; l < h.Before.End; l++ {
			line("-", a[l])
		}
		for l := h.After.Start; l < h.After.End; l++ {
			line("+", b[l])
		}
		to := min(h.Before.End+context, len(a))
		if i+1 < len(hunks) {
			to = min(to, hunks[i+1].Before.Start)
		}
		for l := h.Before.End; l < to; l++ {
			line(" ", a[l])
		}
		shown = to
	}
	return out
}

// agentSignInChosen is the sign-in method the user picked, -1 for none.
type agentSignInChosen struct {
	st   *agentState
	sess *agent.Session
	need *agent.SignInNeeded
	i    int
}

// agentSignIn asks the user how to sign in to the agent, which waits.
func (m *Model) agentSignIn(st *agentState, sess *agent.Session, need *agent.SignInNeeded) tea.Cmd {
	st.sess = sess // for :agent-stop
	names := make([]string, len(need.Methods))
	for i, sm := range need.Methods {
		names[i] = sm.Label()
	}
	m.agentAppend(st, need.Agent+" wants you to sign in first.\n", "")
	answered := make(chan int, 1)
	m.question(question{title: need.Agent + " wants you to sign in", actions: names, reply: answered, agent: st})
	go func() {
		i := <-answered
		select {
		case st.msgs <- agentSignInChosen{st, sess, need, i}:
		case <-st.done:
		}
	}()
	return st.listen()
}

// agentSignInMsg signs in the way the user picked: through the agent,
// or by running it in a terminal for the user to answer.
func (m *Model) agentSignInMsg(msg agentSignInChosen) tea.Cmd {
	st := msg.st
	if st != m.agent {
		return nil
	}
	if msg.i < 0 || msg.i >= len(msg.need.Methods) {
		m.stopAgent(false)
		m.agentAppend(st, "Not signed in; :agent asks again.\n", "")
		m.message = "Not signed in to " + msg.need.Agent
		return nil
	}
	method := msg.need.Methods[msg.i]
	if method.Terminal != nil {
		m.stopAgent(false)
		argv := append([]string{st.cfg.Command[0]}, method.Terminal...)
		env := append(append(os.Environ(), st.cfg.Env...), method.Env...)
		t, err := runTerminal(argv, strings.Join(argv, " "), m.opts.Root, env, m.terminalSize())
		if err != nil {
			m.fail("signing in: " + err.Error())
			return nil
		}
		m.agentAppend(st, "Sign in in the terminal, then :agent again.\n", "")
		cmd := m.showTerminal(t)
		m.message = "Sign in to " + msg.need.Agent + " here, then :agent again"
		return cmd
	}
	m.agentAppend(st, "Signing in: "+method.Name+"…\n", "")
	m.message = "Signing in to " + msg.need.Agent + "; it may open your browser"
	sess := msg.sess
	return func() tea.Msg {
		return agentStarted{st, sess, sess.SignIn(context.Background(), method.ID)}
	}
}

// resourceName names a file's text given with a prompt.
func resourceName(r agent.Resource) string {
	if r.From == 0 {
		return displayPath(r.Path)
	}
	if r.From == r.To {
		return fmt.Sprintf("%s, line %d", displayPath(r.Path), r.From)
	}
	return fmt.Sprintf("%s, lines %d to %d", displayPath(r.Path), r.From, r.To)
}

// agentSelection is :agent-selection [prompt]: the selections' text, or
// the whole file when nothing is selected, goes with the prompt, or with
// the next one typed in the agent's pane.
func (m *Model) agentSelection(prompt string) tea.Cmd {
	m.backToFile()
	b := m.b
	if b.path == "" || b.panel || b.term != nil {
		m.fail("the window shown has no file to give the agent")
		return nil
	}
	path, _ := filepath.Abs(b.path)
	t := b.ed.Text()
	var files []agent.Resource
	for _, r := range b.ed.Selection().Ranges {
		if r.To() <= text.NextGraphemeBoundary(t, r.From()) {
			continue // a cursor, not a selection
		}
		from, to := r.LineRange(t)
		files = append(files, agent.Resource{Path: path, Text: r.Fragment(t), From: from + 1, To: to + 1})
	}
	if len(files) == 0 {
		files = []agent.Resource{{Path: path, Text: t.String()}}
	}
	cmd := m.agentCommand("")
	st := m.agent
	if st == nil {
		return cmd // it did not start, and said why
	}
	st.files = append(st.files, files...)
	if prompt == "" {
		names := make([]string, len(st.files))
		for i, f := range st.files {
			names[i] = resourceName(f)
		}
		m.message = "The next prompt goes with " + strings.Join(names, "; ")
		return cmd
	}
	if st.starting {
		st.queued = prompt
		return cmd
	}
	return tea.Batch(cmd, m.agentPrompt(st, prompt))
}

// agentShowTimeAfter is how long a tool call runs before its line shows
// for how long; agentTickEvery, how often that is brought up to date.
var agentShowTimeAfter, agentTickEvery = 2 * time.Second, time.Second

// agentTick brings the running tool call's time up to date.
type agentTick struct{ st *agentState }

// agentTicking makes sure a tick comes while a tool call runs.
func (st *agentState) tick() tea.Cmd {
	if st.ticking {
		return nil
	}
	st.ticking = true
	return tea.Tick(agentTickEvery, func(time.Time) tea.Msg { return agentTick{st} })
}

// agentTickMsg shows for how long the last tool call has been running,
// while its line is the transcript's last.
func (m *Model) agentTickMsg(msg agentTick) tea.Cmd {
	st := msg.st
	st.ticking = false
	if st != m.agent {
		return nil
	}
	tl := st.toolLine
	call, ok := st.tools[tl.id]
	if !ok || call.Status == "completed" || call.Status == "failed" || !st.working {
		return nil
	}
	if took := time.Since(st.started[tl.id]); took >= agentShowTimeAfter && m.agentToolLineLast(st) {
		m.agentToolLine(st, tl.id, tl.line+fmt.Sprintf(" (%ds)", int(took.Seconds())))
		st.toolLine.line = tl.line
	}
	return st.tick()
}

// agentToolLine shows a tool call's line: in place of its last one when
// that is still the transcript's end, else after it.
func (m *Model) agentToolLine(st *agentState, id, line string) {
	st.toolLine.line = line
	b := st.b
	tl := st.toolLine
	if tl.id == id && m.agentToolLineLast(st) {
		writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: tl.from, To: tl.to, Text: "\n" + line}}) })
		b.ed.Commit()
		b.saved = b.ed.Revision()
		st.toolLine.to = tl.from + len("\n"+line)
		return
	}
	m.agentAppend(st, "\n"+line, "tool")
	from := st.b.ed.Text().Len()
	if st.typed != "" {
		from -= len(st.typed) + len("› ")
	}
	from -= len("\n" + line)
	st.toolLine.id, st.toolLine.from, st.toolLine.to = id, from, from+len("\n"+line)
}

// agentToolLineLast is whether the last tool call's line is the end of
// the transcript, before what is being typed.
func (m *Model) agentToolLineLast(st *agentState) bool {
	b := st.b
	if b == nil || m.bufferIndex(b) < 0 || st.last != "tool" {
		return false
	}
	end := b.ed.Text().Len()
	if st.typed != "" {
		end -= len(st.typed) + len("› ")
	}
	return st.toolLine.to == end
}

// modeName is the name of the mode of an id, else the id.
func modeName(modes []agent.Mode, id string) string {
	for _, md := range modes {
		if md.ID == id {
			return md.Name
		}
	}
	return id
}

// agentModeItem is a mode in :agent-mode's picker.
type agentModeItem string

// agentModeSet says the agent changed its mode, or why not.
type agentModeSet struct {
	st  *agentState
	id  string
	err error
}

// agentMode is :agent-mode [mode]: it changes the agent's way of working
// to the mode of a name or id, or lists the modes to pick one.
func (m *Model) agentMode(arg string) tea.Cmd {
	st := m.agent
	if st == nil || st.sess == nil || st.starting {
		m.fail("no agent is running; :agent starts it")
		return nil
	}
	modes, current := st.sess.Modes()
	if len(modes) == 0 {
		// Some agents, as opencode, offer their modes as a setting.
		for _, s := range st.sess.Settings() {
			if s.Category == "mode" {
				return m.agentSet(s.ID, arg)
			}
		}
		m.fail(st.sess.Agent + " offers no modes")
		return nil
	}
	if arg == "" {
		m.picker, m.pickerKind = picker.New(st.sess.Agent+" modes"), "agent_modes"
		m.picker.Ordered = true
		items := make([]picker.Item, len(modes))
		for i, md := range modes {
			label := md.Name
			if md.ID == current {
				label += " (current)"
			}
			if md.Description != "" {
				label += "  " + md.Description
			}
			items[i] = picker.Item{Label: label, Value: agentModeItem(md.ID)}
		}
		m.picker.SetItems(items)
		return nil
	}
	var names []string
	for _, md := range modes {
		if strings.EqualFold(md.ID, arg) || strings.EqualFold(md.Name, arg) {
			return m.setAgentMode(st, md.ID)
		}
		names = append(names, md.ID)
	}
	m.fail(fmt.Sprintf("%s has no mode %q%s; it has %s", st.sess.Agent, arg, didYouMean(arg, names), strings.Join(names, ", ")))
	return nil
}

// setAgentMode asks the agent to change its mode.
func (m *Model) setAgentMode(st *agentState, id string) tea.Cmd {
	sess := st.sess
	return func() tea.Msg {
		return agentModeSet{st, id, sess.SetMode(context.Background(), id)}
	}
}

func (m *Model) agentModeSetMsg(msg agentModeSet) {
	st := msg.st
	if st != m.agent {
		return
	}
	if msg.err != nil {
		m.fail(msg.err.Error())
		return
	}
	modes, _ := st.sess.Modes()
	m.agentAppend(st, "\nMode: "+modeName(modes, msg.id)+"\n", "")
	m.message = st.sess.Agent + " is in the mode " + modeName(modes, msg.id) + " now"
}

// lastOutputLine is the last line of s with text, cut to 200 characters.
func lastOutputLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, " \t\r\n"), "\n")
	last := strings.TrimSpace(strings.ReplaceAll(lines[len(lines)-1], "\t", "    "))
	if r := []rune(last); len(r) > 200 {
		last = string(r[:200]) + "…"
	}
	return last
}

// agentUnfinished marks the tool calls a turn ended without finishing,
// as the command running when it was cancelled, so that none looks as
// if it still ran: the last line in place, others in one line after.
func (m *Model) agentUnfinished(st *agentState) {
	var others []string
	for id, call := range st.tools {
		if call.Status == "completed" || call.Status == "failed" || call.Status == "unfinished" {
			continue
		}
		call.Status = "unfinished"
		st.tools[id] = call
		if id == st.toolLine.id && m.agentToolLineLast(st) {
			m.agentToolLine(st, id, "⊘ "+call.Title+" (did not finish)")
			continue
		}
		others = append(others, call.Title)
	}
	if len(others) > 0 {
		sort.Strings(others)
		m.agentAppend(st, "\n⊘ did not finish: "+strings.Join(others, ", "), "tool")
	}
}

// agentCommandItem is a slash command in :agent-commands' picker.
type agentCommandItem string

// agentCommands lists the slash commands the agent offers; picking one
// opens the command line on :agent and it, to give it the rest.
func (m *Model) agentCommands() tea.Cmd {
	st := m.agent
	if st == nil || st.sess == nil || st.starting {
		m.fail("no agent is running; :agent starts it")
		return nil
	}
	cmds := st.sess.Commands()
	if len(cmds) == 0 {
		m.fail(st.sess.Agent + " offers no slash commands")
		return nil
	}
	m.picker, m.pickerKind = picker.New(st.sess.Agent+" commands"), "agent-commands"
	items := make([]picker.Item, len(cmds))
	for i, c := range cmds {
		label := "/" + c.Name
		switch {
		case strings.HasPrefix(c.Hint, "<") || strings.HasPrefix(c.Hint, "["):
			label += " " + c.Hint // written as usage already
		case c.Hint != "":
			label += " <" + c.Hint + ">"
		}
		if c.Description != "" {
			label += "  " + oneLine(c.Description)
		}
		items[i] = picker.Item{Label: label, Value: agentCommandItem(c.Name)}
	}
	m.picker.SetItems(items)
	return nil
}

// agentPastItem is an earlier session in :agent-sessions' picker.
type agentPastItem agent.Past

// agentPastListed carries the agent's earlier sessions, or why not.
type agentPastListed struct {
	st   *agentState
	past []agent.Past
	err  error
}

// agentSessions lists the agent's earlier sessions in this folder, to
// continue one.
func (m *Model) agentSessions() tea.Cmd {
	st := m.agent
	if st == nil || st.sess == nil || st.starting {
		m.fail("no agent is running; :agent starts it")
		return nil
	}
	sess := st.sess
	m.message = "Asking " + sess.Agent + " for its sessions…"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		past, err := sess.Past(ctx)
		return agentPastListed{st, past, err}
	}
}

func (m *Model) agentPastListedMsg(msg agentPastListed) {
	st := msg.st
	if st != m.agent {
		return
	}
	if msg.err != nil {
		m.fail(msg.err.Error())
		return
	}
	if len(msg.past) == 0 {
		m.message = st.sess.Agent + " has no earlier sessions in this folder"
		return
	}
	m.message = ""
	m.picker, m.pickerKind = picker.New(st.sess.Agent+" sessions"), "agent-sessions"
	m.picker.Ordered = true
	items := make([]picker.Item, len(msg.past))
	for i, p := range msg.past {
		label := p.Title
		if label == "" {
			label = p.ID
		}
		if !p.Updated.IsZero() {
			label = p.Updated.Local().Format("Jan 2 15:04") + "  " + label
		}
		items[i] = picker.Item{Label: label, Value: agentPastItem(p)}
	}
	m.picker.SetItems(items)
}

// loadAgentSession continues an earlier session in the pane: the agent
// tells its conversation again below what is there.
func (m *Model) loadAgentSession(p agent.Past) tea.Cmd {
	st := m.agent
	if st == nil || st.sess == nil {
		return nil
	}
	if st.working {
		m.fail(st.sess.Agent + " is working; :agent-cancel stops it, then load the session")
		return nil
	}
	title := p.Title
	if title == "" {
		title = p.ID
	}
	st.working, st.loading = true, title
	m.agentAppend(st, "\n── "+title+" ──\n", "")
	m.message = "Loading " + title + "…"
	sess := st.sess
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_ = sess.Load(ctx, p.ID) // the end comes as agent.Loaded
		return nil
	}
}

// agentSettingItem is a setting in :agent-set's picker; agentValueItem
// one of its values.
type (
	agentSettingItem string
	agentValueItem   struct{ setting, value string }
)

// agentSettingSet says a setting changed, or why not.
type agentSettingSet struct {
	st             *agentState
	setting, value string
	err            error
}

// valueName is the name of a setting's value, else the value.
func valueName(s agent.Setting, value string) string {
	if s.Bool {
		if value == "true" {
			return "on"
		}
		return "off"
	}
	for _, v := range s.Values {
		if v.ID == value {
			return v.Name
		}
	}
	return value
}

// boolValues are the values of an on/off setting.
var boolValues = []agent.Value{{ID: "true", Name: "on"}, {ID: "false", Name: "off"}}

// agentSet is :agent-set [setting [value]]: it changes one of the
// session's settings, as the model the agent uses; without a value it
// lists the setting's values, without a setting the settings.
func (m *Model) agentSet(name, want string) tea.Cmd {
	st := m.agent
	if st == nil || st.sess == nil || st.starting {
		m.fail("no agent is running; :agent starts it")
		return nil
	}
	settings := st.sess.Settings()
	if len(settings) == 0 {
		m.fail(st.sess.Agent + " offers no settings")
		return nil
	}
	if name == "" {
		m.picker, m.pickerKind = picker.New(st.sess.Agent+" settings"), "agent_settings"
		m.picker.Ordered = true
		items := make([]picker.Item, len(settings))
		for i, s := range settings {
			label := s.Name + ": " + valueName(s, s.Current)
			if s.Description != "" {
				label += "  " + oneLine(s.Description)
			}
			items[i] = picker.Item{Label: label, Value: agentSettingItem(s.ID)}
		}
		m.picker.SetItems(items)
		return nil
	}
	var setting *agent.Setting
	var names []string
	for i, s := range settings {
		if strings.EqualFold(s.ID, name) || strings.EqualFold(s.Name, name) {
			setting = &settings[i]
		}
		names = append(names, s.ID)
	}
	if setting == nil {
		m.fail(fmt.Sprintf("%s has no setting %q%s; it has %s", st.sess.Agent, name, didYouMean(name, names), strings.Join(names, ", ")))
		return nil
	}
	values := setting.Values
	if setting.Bool {
		values = boolValues
	}
	if want == "" {
		m.picker, m.pickerKind = picker.New(setting.Name), "agent_values"
		m.picker.Ordered = true
		items := make([]picker.Item, len(values))
		for i, v := range values {
			label := v.Name
			if v.ID == setting.Current {
				label += " (current)"
			}
			if v.Description != "" {
				label += "  " + oneLine(v.Description)
			}
			items[i] = picker.Item{Label: label, Value: agentValueItem{setting.ID, v.ID}}
		}
		m.picker.SetItems(items)
		return nil
	}
	var ids []string
	for _, v := range values {
		if strings.EqualFold(v.ID, want) || strings.EqualFold(v.Name, want) {
			return m.setAgentSetting(st, setting.ID, v.ID)
		}
		ids = append(ids, v.ID)
	}
	m.fail(fmt.Sprintf("%s has no value %q%s; it is one of %s", setting.Name, want, didYouMean(want, ids), strings.Join(ids, ", ")))
	return nil
}

// setAgentSetting asks the agent to change a setting.
func (m *Model) setAgentSetting(st *agentState, setting, value string) tea.Cmd {
	sess := st.sess
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return agentSettingSet{st, setting, value, sess.Set(ctx, setting, value)}
	}
}

func (m *Model) agentSettingSetMsg(msg agentSettingSet) {
	st := msg.st
	if st != m.agent {
		return
	}
	if msg.err != nil {
		m.fail(msg.err.Error())
		return
	}
	for _, s := range st.sess.Settings() {
		if s.ID == msg.setting {
			line := s.Name + ": " + valueName(s, msg.value)
			m.agentAppend(st, "\n"+line+"\n", "")
			m.message = st.sess.Agent + " " + line
			return
		}
	}
}

// agentSettingNames and agentValueNames complete :agent-set.
func (m *Model) agentSettingNames() []string {
	if m.agent == nil || m.agent.sess == nil {
		return nil
	}
	var out []string
	for _, s := range m.agent.sess.Settings() {
		out = append(out, s.ID)
	}
	return out
}

func (m *Model) agentValueNames(setting string) []string {
	if m.agent == nil || m.agent.sess == nil {
		return nil
	}
	for _, s := range m.agent.sess.Settings() {
		if strings.EqualFold(s.ID, setting) || strings.EqualFold(s.Name, setting) {
			values := s.Values
			if s.Bool {
				values = boolValues
			}
			var out []string
			for _, v := range values {
				out = append(out, v.ID)
			}
			return out
		}
	}
	return nil
}

// usageText says how much of its context a session uses and what it
// cost so far, as "12% of its context, $0.42 so far", or "".
func usageText(u agent.Usage) string {
	var parts []string
	if u.Size > 0 {
		parts = append(parts, fmt.Sprintf("%d%% of its context", u.Used*100/u.Size))
	}
	switch {
	case u.Currency == "USD":
		parts = append(parts, fmt.Sprintf("$%.2f so far", u.Cost))
	case u.Currency != "":
		parts = append(parts, fmt.Sprintf("%.2f %s so far", u.Cost, u.Currency))
	}
	return strings.Join(parts, ", ")
}

// planBlock is a plan's text in the transcript.
type planBlock struct {
	id       string
	from, to int
	shown    bool
}

// agentPlan shows a plan: in place of the last one of its id when that
// is still the transcript's end, so a checklist the agent ticks off
// stays one block, else after it.
func (m *Model) agentPlan(st *agentState, id, shown string) {
	b := st.b
	pb := st.planBlock
	if pb.shown && pb.id == id && st.last == "plan" && b != nil && m.bufferIndex(b) >= 0 && pb.to == m.agentEnd(st) {
		writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: pb.from, To: pb.to, Text: shown}}) })
		b.ed.Commit()
		b.saved = b.ed.Revision()
		st.planBlock.to = pb.from + len(shown)
		return
	}
	m.agentAppend(st, shown, "plan")
	end := m.agentEnd(st)
	st.planBlock = planBlock{id: id, from: end - len(shown), to: end, shown: true}
}

// agentEnd is where the transcript ends, before what is being typed.
func (m *Model) agentEnd(st *agentState) int {
	end := st.b.ed.Text().Len()
	if st.typed != "" {
		end -= len(st.typed) + len("› ")
	}
	return end
}
