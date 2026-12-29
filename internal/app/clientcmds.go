package app

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
)

// executeCommand carries out a lens's or code action's command: those in
// hlsp.ClientCommands here, the others by asking the server.
func (m *Model) executeCommand(c *hlsp.Client, cmd hlsp.Command) tea.Cmd {
	switch cmd.Command {
	case "rust-analyzer.runSingle":
		return m.runRunnable(cmd.Arguments)
	case "rust-analyzer.showReferences", "editor.action.showReferences":
		locs, err := hlsp.ShowReferences(cmd.Arguments)
		return m.lspLocations(lspLocations{name: "references", client: c, locs: locs, err: err})
	}
	m.syncDocuments() // the server sees edits before the command
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		return lspExecuted{c.Execute(ctx, cmd)}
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

// runnableItem is a picker item of :runnables.
type runnableItem struct{ raw json.RawMessage }

type lspRunnables struct {
	items []json.RawMessage
	err   error
}

// runnables is :runnables: a picker of what rust-analyzer can run at the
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
func (m *Model) workspaceCommands(name string) tea.Cmd {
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
				return m.executeCommand(c, hlsp.Command{Command: cmd})
			}
			items = append(items, picker.Item{Label: cmd + "  " + c.Config.Name, Value: workspaceCommand{c, cmd}})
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
	m.picker.SetItems(items)
	return nil
}

func (m *Model) runWorkspaceCommand(w workspaceCommand) tea.Cmd {
	m.message = "Running " + w.name
	return m.executeCommand(w.client, hlsp.Command{Command: w.name})
}
