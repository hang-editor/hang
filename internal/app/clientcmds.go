package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/ui/picker"
	"typefox.dev/lsp"
)

// executeCommand carries out a lens's or code action's command: those in
// hlsp.ClientCommands here, the others by asking the server, which says
// in the status line when it finished.
func (m *Model) executeCommand(c *hlsp.Client, cmd hlsp.Command) tea.Cmd {
	return m.runServerCommand(c, cmd, false)
}

// runServerCommand is executeCommand; a quiet command, as a completion's,
// does not say when it finished.
func (m *Model) runServerCommand(c *hlsp.Client, cmd hlsp.Command, quiet bool) tea.Cmd {
	if c, ok := m.debugCommands[cmd.Command]; ok && m.host != nil {
		return m.debugLens(cmd.Command, m.configLensDebugger(c), cmd.Arguments)
	}
	if ld, ok := lensDebuggers[cmd.Command]; ok {
		return m.debugLens(cmd.Command, ld, cmd.Arguments)
	}
	switch cmd.Command {
	case "rust-analyzer.runSingle":
		return m.runRunnable(cmd.Arguments)
	case "rust-analyzer.showReferences", "editor.action.showReferences":
		locs, err := hlsp.ShowReferences(cmd.Arguments)
		return m.lspLocations(lspLocations{name: "references", client: c, locs: locs, err: err})
	}
	m.syncDocuments() // the server sees edits before the command
	m.commandSeq++
	token := fmt.Sprintf("hang-command-%d", m.commandSeq)
	name := cmd.Title
	if name == "" {
		name = cmd.Command
	}
	run := &commandRun{name: name, client: c, start: time.Now(), quiet: quiet}
	if m.commandRuns == nil {
		m.commandRuns = map[string]*commandRun{}
	}
	m.commandRuns[token] = run
	if !quiet {
		m.message = "Running " + name + "…"
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		_, err := c.ExecuteWithProgress(ctx, cmd, token)
		return lspExecuted{run, err}
	}
}

// commandRun is a server command hang asked for, until it finished: the
// server answered, and the work it reported on the command's token
// ended.
type commandRun struct {
	name     string
	client   *hlsp.Client
	start    time.Time
	quiet    bool
	answered bool
	finished bool
	// working is the work reported for it that has not ended; title is
	// its title, last the newest it said, as "Running tests: PASS".
	working     int
	title, last string
	// said is what the server told the user while it ran, as gopls's
	// "all tests passed", and failed whether that was an error: the
	// command's result.
	said, saidAll string
	failed        bool
	// err is the server's error answer: the command failed.
	err error
	// took is how long it ran, once finished.
	took time.Duration
}

// commandSaid keeps what a server tells the user while its commands run
// as their result, and reports whether a command took it.
func (m *Model) commandSaid(ev hlsp.Message) bool {
	if ev.Type > lsp.Info {
		return false
	}
	said := func(r *commandRun) {
		// The first line says it; the rest, as a test run's output, is
		// shown when the command failed.
		r.saidAll = strings.TrimSpace(ev.Text)
		r.said, _, _ = strings.Cut(r.saidAll, "\n")
		r.failed = ev.Type == lsp.Error
	}
	running := false
	for _, r := range m.commandRuns {
		if r.client == ev.Client {
			said(r)
			running = true
		}
	}
	if running {
		return true
	}
	// A command that finished without a result takes what its server
	// says shortly after, as zirric lsp's test summary: the newest one.
	for i := len(m.lateRuns) - 1; i >= 0; i-- {
		if r := m.lateRuns[i]; r.client == ev.Client {
			m.lateRuns = slices.Delete(m.lateRuns, i, i+1)
			said(r)
			m.sayFinished(r)
			return true
		}
	}
	return false
}

// commandSettle is how long a command that reported no work yet may
// still begin some after its answer: the progress the server sent before
// it comes to hang separately, and may come later.
var commandSettle = 200 * time.Millisecond

// commandSettled is a command's answer, commandSettle later.
type commandSettled struct{ run *commandRun }

// commandLate is how long a command that finished without a result
// takes what its server says as one: a server may answer and finish its
// work before it tells the result.
var commandLate = 2 * time.Second

// commandLateEnded ends a finished command's wait for its result.
type commandLateEnded struct{ run *commandRun }

// commandExecuted is the server's answer to a command.
func (m *Model) commandExecuted(msg lspExecuted) tea.Cmd {
	run := msg.run
	run.answered = true
	// An error answer may come before what the server said about it, as
	// gopls's failed tests: it waits as any answer.
	run.err = msg.err
	if run.working > 0 {
		return nil // its work says when it ends
	}
	return tea.Tick(commandSettle, func(time.Time) tea.Msg { return commandSettled{run} })
}

// commandSettledMsg finishes a command whose work did not begin, or
// ended.
func (m *Model) commandSettledMsg(msg commandSettled) tea.Cmd {
	if !msg.run.finished && msg.run.working == 0 {
		return m.finishCommand(msg.run)
	}
	return nil
}

// commandProgress follows the work a server reports for the commands it
// runs, and says when one finished.
func (m *Model) commandProgress(ev hlsp.Progress) tea.Cmd {
	// Only the work on the command's own token is its: work a server
	// begins on its own token meanwhile, such as loading packages, may
	// end before the command's work begins.
	run := m.commandRuns[ev.Token]
	if run == nil {
		return nil
	}
	say := func(msg string) {
		msg = lastOutputLine(msg) // a report may be a test run's whole output
		switch {
		case msg == "":
		case run.title == "":
			run.last = msg
		default:
			run.last = run.title + ": " + msg
		}
	}
	switch ev.Kind {
	case "begin":
		run.working++
		run.title, run.last = ev.Title, ev.Title
		say(ev.Message)
	case "report":
		say(ev.Message)
	case "end":
		say(ev.Message)
		if run.working > 0 {
			run.working--
		}
		if run.working == 0 && run.answered {
			return m.finishCommand(run)
		}
	}
	return nil
}

// finishCommand says a command finished, and how long it took, with the
// last its work said, as a test run's result. Without a result, it waits
// commandLate for one.
func (m *Model) finishCommand(run *commandRun) tea.Cmd {
	run.finished = true
	m.dropCommandRun(run)
	if run.quiet {
		return nil
	}
	run.took = time.Since(run.start).Round(100 * time.Millisecond)
	m.sayFinished(run)
	if run.said != "" || run.err != nil || run.failed {
		return nil
	}
	m.lateRuns = append(m.lateRuns, run)
	return tea.Tick(commandLate, func(time.Time) tea.Msg { return commandLateEnded{run} })
}

// commandLateEndedMsg stops waiting for a finished command's result.
func (m *Model) commandLateEndedMsg(msg commandLateEnded) {
	m.lateRuns = slices.DeleteFunc(m.lateRuns, func(r *commandRun) bool { return r == msg.run })
}

// sayFinished says a command finished, how long it took and its result.
func (m *Model) sayFinished(run *commandRun) {
	took := run.took
	line := fmt.Sprintf("%s finished in %v", run.name, took)
	if run.err != nil {
		line = fmt.Sprintf("%s failed after %v", run.name, took)
	}
	switch {
	case run.said != "":
		line += ": " + run.said
	case run.err != nil:
		line += ": " + run.err.Error()
	case run.last != "" && run.last != run.name:
		line += ": " + run.last
	}
	if run.err == nil && !run.failed {
		m.message, m.isError = oneLine(line), false
		return
	}
	m.fail(oneLine(line))
	if run.saidAll != run.said {
		m.hover = run.name + " failed:\n" + run.saidAll
	}
}

func (m *Model) dropCommandRun(run *commandRun) {
	for token, r := range m.commandRuns {
		if r == run {
			delete(m.commandRuns, token)
		}
	}
}

// runnable is rust-analyzer's Runnable (its LSP extensions): a cargo
// command or, with kind "shell", a program.
type runnable struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Args  struct {
		Environment    map[string]string `json:"environment"`
		Cwd            string            `json:"cwd"`
		WorkspaceRoot  string            `json:"workspaceRoot"`
		OverrideCargo  string            `json:"overrideCargo"`
		CargoArgs      []string          `json:"cargoArgs"`
		CargoExtraArgs []string          `json:"cargoExtraArgs"`
		ExecutableArgs []string          `json:"executableArgs"`
		Program        string            `json:"program"`
		Args           []string          `json:"args"`
	} `json:"args"`
}

// runRunnable runs rust-analyzer's runSingle argument with :run, in its
// folder and with its environment, so that it can be rerun and stopped.
func (m *Model) runRunnable(args []json.RawMessage) tea.Cmd {
	var r runnable
	if len(args) == 0 || json.Unmarshal(args[0], &r) != nil {
		m.fail("rust-analyzer.runSingle: no runnable")
		return nil
	}
	var argv []string
	switch r.Kind {
	case "shell":
		argv = append([]string{r.Args.Program}, r.Args.Args...)
	default: // cargo
		cargo := r.Args.OverrideCargo
		if cargo == "" {
			cargo = "cargo"
		}
		argv = append(append([]string{cargo}, r.Args.CargoArgs...), r.Args.CargoExtraArgs...)
		if len(r.Args.ExecutableArgs) > 0 {
			argv = append(append(argv, "--"), r.Args.ExecutableArgs...)
		}
	}
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = shellQuote(a)
	}
	dir := r.Args.Cwd
	if dir == "" {
		dir = r.Args.WorkspaceRoot
	}
	var env []string
	for k, v := range r.Args.Environment {
		env = append(env, k+"="+v)
	}
	sort.Strings(env)
	return m.runIn(strings.Join(quoted, " "), dir, env)
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellQuote quotes s for sh, unless it needs none.
func shellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// runnableItem is a picker item of :rust-runnables.
type runnableItem struct{ raw json.RawMessage }

type lspRunnables struct {
	items []json.RawMessage
	err   error
}

// runnables is :rust-runnables: a picker of what rust-analyzer can run at the
// cursor (experimental/runnables); the chosen one runs with :run.
func (m *Model) runnables() tea.Cmd {
	m.syncDocuments()
	var d *document
	for _, doc := range m.b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.Runnables) {
			d = doc
			break
		}
	}
	if d == nil {
		m.fail("no language server offers runnables for " + m.b.name())
		return nil
	}
	c, uri, t := d.srv.client, d.uri, m.b.ed.Text()
	pos := hlsp.Position(t, m.b.ed.Selection().PrimaryRange().Cursor(t), c.Encoding)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		items, err := c.RunnablesAt(ctx, uri, pos)
		return lspRunnables{items, err}
	}
}

func (m *Model) lspRunnables(msg lspRunnables) {
	if msg.err != nil {
		m.fail("runnables: " + oneLine(msg.err.Error()))
		return
	}
	var items []picker.Item
	for _, raw := range msg.items {
		var r runnable
		if json.Unmarshal(raw, &r) == nil && r.Label != "" {
			items = append(items, picker.Item{Label: r.Label, Value: runnableItem{raw}})
		}
	}
	if len(items) == 0 {
		m.message = "Nothing to run here."
		return
	}
	m.picker, m.pickerKind = picker.New("Runnables"), "runnables"
	m.picker.Ordered = true // as the server lists them: nearest first
	m.picker.SetItems(items)
}

// workspaceCommand is a command a server offers, as a picker item.
type workspaceCommand struct {
	client *hlsp.Client
	name   string
}

// workspaceCommands is :lsp-workspace-command, as Helix's: without a name,
// a picker of the commands the buffer's servers offer
// (executeCommandProvider); with one, that command runs, without
// arguments.
func (m *Model) workspaceCommands(line string) tea.Cmd {
	name, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
	var args []json.RawMessage
	if rest != "" {
		var err error
		if args, err = commandArgs(rest, m.bufferURI()); err != nil {
			m.fail(":lsp-workspace-command: " + err.Error())
			return nil
		}
	}
	var items []picker.Item
	seen := map[*hlsp.Client]bool{}
	for _, d := range m.b.docs {
		c := d.srv.client
		if !d.open || c == nil || seen[c] {
			continue
		}
		seen[c] = true
		for _, cmd := range c.Commands() {
			if name == cmd {
				m.message = "Running " + cmd
				return m.runCommandWithArgs(c, hlsp.Command{Command: cmd, Arguments: args})
			}
			items = append(items, picker.Item{Label: cmd + "\x00" + c.Config.Name, Value: workspaceCommand{c, cmd}})
		}
	}
	switch {
	case name != "":
		m.fail("no language server of " + m.b.name() + " offers " + name)
		return nil
	case len(items) == 0:
		m.fail("no language server of " + m.b.name() + " offers commands")
		return nil
	}
	m.picker, m.pickerKind = picker.New("Workspace commands"), "workspace_commands"
	rows := make([][]string, len(items))
	for i, it := range items {
		rows[i] = strings.Split(it.Label, "\x00")
	}
	for i, label := range picker.Columns(rows) {
		items[i].Label = label
	}
	m.picker.SetItems(items)
	return nil
}

func (m *Model) runWorkspaceCommand(w workspaceCommand) tea.Cmd {
	m.message = "Running " + w.name
	return m.runCommandWithArgs(w.client, hlsp.Command{Command: w.name})
}

// workspaceTimeout is how long a workspace command may run: some run
// tests or build a project.
const workspaceTimeout = 10 * time.Minute

// workspaceDone is the end of a workspace command: what the server
// answered, or why it failed.
type workspaceDone struct {
	name   string
	result json.RawMessage
	took   time.Duration
	err    error
}

// runCommandWithArgs runs a workspace command and says when it is done;
// when the server refuses it for its arguments, the error says how to
// give them.
func (m *Model) runCommandWithArgs(c *hlsp.Client, cmd hlsp.Command) tea.Cmd {
	m.syncDocuments()
	m.message = "Running " + cmd.Command + "…"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), workspaceTimeout)
		defer cancel()
		start := time.Now()
		res, err := c.ExecuteResult(ctx, cmd)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "argument") {
			err = fmt.Errorf("%w (give them as JSON: :lsp-workspace-command %s <arguments>, %%{buffer_uri} is the file's URI)", err, cmd.Command)
		}
		return workspaceDone{cmd.Command, res, time.Since(start), err}
	}
}

// workspaceDone reports a finished workspace command: its result, if it
// has one, in the status line, and whole in a popup when it is long.
func (m *Model) workspaceDone(msg workspaceDone) {
	if msg.err != nil {
		m.fail(msg.name + ": " + oneLine(msg.err.Error()))
		m.hover = msg.name + " failed:\n" + msg.err.Error()
		return
	}
	took := msg.took.Round(100 * time.Millisecond)
	res := strings.TrimSpace(string(msg.result))
	switch res {
	case "", "null", "{}", "[]", `""`, "true":
		m.message = fmt.Sprintf("%s finished in %v", msg.name, took)
		return
	}
	var s string
	short := res
	if json.Unmarshal(msg.result, &s) != nil { // not a string: JSON, compact in the status line
		s = res
		var buf bytes.Buffer
		if json.Indent(&buf, msg.result, "", "  ") == nil {
			s = buf.String()
		}
		buf.Reset()
		if json.Compact(&buf, msg.result) == nil {
			short = buf.String()
		}
	} else {
		short = oneLine(s)
	}
	m.message = fmt.Sprintf("%s finished in %v: %s", msg.name, took, short)
	if strings.Contains(s, "\n") || len(s) > 60 {
		m.hover = msg.name + ":\n" + s
	}
}

// bufferURI is the URI of the shown buffer's document.
func (m *Model) bufferURI() string {
	for _, d := range m.b.docs {
		return d.uri
	}
	if m.b.path != "" {
		return hlsp.URI(m.b.path)
	}
	return ""
}

// commandArgs reads the arguments of :lsp-workspace-command: JSON values
// separated by spaces, where a bare word is a string, after replacing
// %{buffer_uri} with uri.
func commandArgs(s, uri string) ([]json.RawMessage, error) {
	s = strings.ReplaceAll(s, "%{buffer_uri}", uri)
	var args []json.RawMessage
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			return args, nil
		}
		if strings.ContainsRune("{[\"-0123456789", rune(s[0])) || strings.HasPrefix(s, "true") || strings.HasPrefix(s, "false") || strings.HasPrefix(s, "null") {
			dec := json.NewDecoder(strings.NewReader(s))
			var v json.RawMessage
			if err := dec.Decode(&v); err != nil {
				return nil, fmt.Errorf("argument %d is not JSON: %v", len(args)+1, err)
			}
			args = append(args, v)
			s = s[dec.InputOffset():]
			continue
		}
		word, rest, _ := strings.Cut(s, " ")
		v, _ := json.Marshal(word)
		args, s = append(args, v), rest
	}
}

// workspaceCommandNames are the commands the shown buffer's servers offer,
// sorted, for completing :lsp-workspace-command.
func (m *Model) workspaceCommandNames() []string {
	var names []string
	for _, d := range m.b.docs {
		if !d.open || d.srv.client == nil {
			continue
		}
		for _, cmd := range d.srv.client.Commands() {
			if !slices.Contains(names, cmd) {
				names = append(names, cmd)
			}
		}
	}
	slices.Sort(names)
	return names
}
