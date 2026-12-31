package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/hang-editor/hang/internal/cmdargs"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/ui/picker"
	"io"
	"net/http"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/dap"
	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
)

// loadConfig (re)loads the Zirric config and rebuilds the keymaps from the
// defaults and its bindings. A broken config leaves the defaults in place
// and says why.
func (m *Model) loadConfig() {
	modes := editor.HelixModes()
	defer func() {
		m.applyOverrides()
		m.modes = modes
		for _, b := range m.bufs {
			b.ed.SetModes(modes, "normal")
		}
		m.pushSettings()
	}()

	m.host.Close()
	m.host, m.busy, m.configErr, m.hooks, m.configDebuggers, m.debugTests, m.clientCommands, m.pluginCommands = nil, "", nil, nil, nil, nil, nil, nil
	m.stopPluginWork()
	m.serverConfigs = m.opts.Servers // the built-in ones, unless the config changes them
	m.agents = m.opts.Agents
	if m.opts.ConfigDir == "" {
		return
	}
	opts := m.opts.Config
	opts.Servers = m.opts.Servers
	opts.Agents = m.opts.Agents
	host, cfg, err := config.Load(m.opts.ConfigDir, opts)
	if errors.Is(err, config.ErrNoConfig) {
		host, cfg, err = config.LoadDefault(opts) // the API's defaults
	}
	if err != nil {
		err = suggestServer(err, m.opts.Servers)
		m.configErr = err
		// The default config instead, so what hang writes in Zirric
		// still works; the error stays shown.
		defer m.fail("config: " + oneLine(err.Error()))
		if host, cfg, err = config.LoadDefault(opts); err != nil {
			return
		}
	}
	m.host = host
	m.serverConfigs = cfg.Servers
	m.agents = cfg.Agents
	var errs []string
	if err := m.configTheme(cfg.Theme); err != nil {
		errs = append(errs, err.Error())
	}
	names := make([]string, 0, len(cfg.Options))
	for name := range cfg.Options {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := m.setOption(name, cfg.Options[name]); err != nil {
			errs = append(errs, "options: "+err.Error())
		}
	}
	for _, b := range cfg.Bindings {
		if b.Event != "" {
			if m.hooks == nil {
				m.hooks = map[string][]*config.Plugin{}
			}
			m.hooks[b.Event] = append(m.hooks[b.Event], b.Plugin)
			continue
		}
		if c := b.PluginCommand; c != nil {
			if isCommand(c.Name) {
				errs = append(errs, fmt.Sprintf("commands: hang has a command %q already; name yours another way", c.Name))
				continue
			}
			if m.pluginCommands == nil {
				m.pluginCommands = map[string]*config.PluginCommand{}
			}
			m.pluginCommands[c.Name] = c
			continue
		}
		if c := b.ClientCommand; c != nil {
			if m.clientCommands == nil {
				m.clientCommands = map[string]*config.ClientCommand{}
			}
			m.clientCommands[c.Command] = c
			continue
		}
		if t := b.DebugTests; t != nil {
			if m.debugTests == nil {
				m.debugTests = map[string]map[string]any{}
			}
			m.debugTests[t.Debugger] = t.Launch
			continue
		}
		if d := b.Debugger; d != nil {
			m.configDebuggers = append(m.configDebuggers, Debugger{
				Config: dap.Config{Name: d.Name, Command: d.Command, PortArg: d.PortArg},
				Files:  d.Files, Launch: d.Launch, NeedsProgram: d.BuiltProgram})
			continue
		}
		if err := bind(&modes, b); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		m.configErr = errors.New(strings.Join(errs, "\n"))
		msg := "config: " + errs[0]
		if len(errs) > 1 {
			msg += fmt.Sprintf(" (and %d more, see :config-error)", len(errs)-1)
		}
		m.fail(msg)
	}
}

// bind applies a binding to its mode. Keys bound in a mode hang does
// not have make it: a plugin's mode, entered with hang.Enter. A name
// close to one of hang's own modes is taken for a typo, which would
// otherwise leave the keys silently unbound.
func bind(modes *[]*editor.Mode, b config.Bind) error {
	var mode *editor.Mode
	for _, md := range *modes {
		if md.Name == b.Mode {
			mode = md
		}
	}
	if mode == nil && !b.Unbind && b.Mode != "" {
		var builtin []string
		for _, md := range editor.HelixModes() {
			builtin = append(builtin, md.Name)
		}
		if s := didYouMean(b.Mode, builtin); s != "" {
			return fmt.Errorf("%q: there is no mode %q%s; a plugin's own mode needs a name further from hang's", b.Keys, b.Mode, s)
		}
		mode = editor.PluginMode(b.Mode)
		*modes = append(*modes, mode)
	}
	if mode == nil {
		return fmt.Errorf("%q: there is no mode %q", b.Keys, b.Mode)
	}
	switch {
	case b.Unbind:
		return mode.Keys.Unbind(b.Keys)
	case b.Plugin != nil:
		return mode.Keys.Rebind(b.Keys, editor.PluginAction("plugin "+b.Keys, b.Help, b.Plugin))
	default:
		if cmd, ok := editor.CommandByName(b.Command); ok && len(b.Args) == 0 {
			return mode.Keys.Rebind(b.Keys, cmd)
		}
		if !isCommand(b.Command) {
			return fmt.Errorf("%q: there is no command %q%s", b.Keys, b.Command, didYouMean(b.Command, commandNames()))
		}
		return mode.Keys.Rebind(b.Keys, editor.CommandAction("command "+b.Keys, b.Command, b.Args, ":"+cmdargs.Line(b.Command, b.Args, false)))
	}
}

// pluginDone delivers the answer of a plugin that took longer than the
// key press waited.
type pluginDone struct {
	result  config.Result
	b       *buffer
	version int
	host    *config.Host
}

func (m *Model) callPlugin(c editor.CallPlugin) tea.Cmd { return m.callPluginWith(c, nil) }

// callPluginWith calls a plugin, with an answer (a *config.Output,
// *config.Response or config.Arguments) as its second argument when it
// is set.
func (m *Model) callPluginWith(c editor.CallPlugin, answer any) tea.Cmd {
	p, ok := c.Plugin.(*config.Plugin)
	if !ok || m.host == nil {
		return nil
	}
	for _, f := range p.Fills {
		if _, ok := c.Filled[f.Field]; f.Asks() && !ok && !p.Given(f.Field) {
			m.askFill(c, f)
			return nil
		}
	}
	return m.callHost(p.Name, c.Ctx, answer, c.Filled, func(s config.Snapshot) <-chan config.Result { return m.host.Call(p, s) })
}

// askFill asks for a field of a command that hang fills in, the next
// key or a line, then calls the command again with the answer.
func (m *Model) askFill(c editor.CallPlugin, f config.Fill) {
	again := func(e *editor.Editor, answer string) {
		filled := map[int]string{f.Field: answer}
		for k, v := range c.Filled {
			filled[k] = v
		}
		e.Emit(editor.CallPlugin{Plugin: c.Plugin, Ctx: c.Ctx, Filled: filled})
	}
	ed := m.b.ed
	if f.Kind == "Prompt" {
		ed.OpenPrompt(f.Label, again)
		return
	}
	ed.AwaitOr(func(key string) { again(ed, key) }, func() {})
}

// replayWait is how long a macro's replay waits for a command of the
// config before it goes on without the result, which comes later.
const replayWait = 2 * time.Second

// callBuiltin carries out a built-in command written in Zirric
// (hang.builtinCommands) with its arguments.
func (m *Model) callBuiltin(name string, c editor.Ctx, args []string) tea.Cmd {
	var p *config.Plugin
	if m.host != nil {
		p = m.host.Builtin(name)
	}
	if p == nil {
		m.fail(name + " is written in Zirric, and no config is loaded to run it")
		return nil
	}
	answer := make(config.Arguments, len(args))
	for i, a := range args {
		answer[i] = a
	}
	return m.callHost(name, c, answer, nil, func(s config.Snapshot) <-chan config.Result { return m.host.Call(p, s) })
}

// callPluginCommand runs a command of the config's own as typed after
// `:`, its arguments filling the command's fields.
func (m *Model) callPluginCommand(c *config.PluginCommand, args []string) tea.Cmd {
	if m.host == nil {
		return nil
	}
	return m.callPluginWith(editor.CallPlugin{Plugin: c.With(args), Ctx: editor.Ctx{Count: 1}}, nil)
}

// stillBusy refuses a call into the config while an earlier one runs: the
// config answers one call at a time, and a call queued behind one that
// never ends would wait forever.
func (m *Model) stillBusy() bool {
	if m.busy == "" {
		return false
	}
	m.fail(fmt.Sprintf("the plugin on %q is still running; :config-reload stops waiting for it", m.busy))
	return true
}

// callHost makes a call into the config's Zirric, named name, with the
// buffer's state, and applies its answer, at once or when it comes.
func (m *Model) callHost(name string, c editor.Ctx, answer any, filled map[int]string, call func(config.Snapshot) <-chan config.Result) tea.Cmd {
	if m.stillBusy() {
		return nil
	}
	snap := config.Snapshot{
		Text: m.b.ed.Text(), Selection: m.b.ed.Selection(), Mode: m.b.ed.Mode().Name,
		Count: c.Count, HasCount: c.HasCount, Register: c.Register, Path: m.b.path, Answer: answer, Filled: filled,
	}
	b, version, host := m.b, m.b.ed.Version(), m.host
	ch := call(snap)
	wait := m.opts.PluginWait
	if m.replaying > 0 { // the macro's next key needs the result
		wait = max(wait, replayWait)
	}
	if m.host != nil && m.host.Builtin(name) != nil {
		// hang's own commands finish before the next key, as the ones
		// written in Go do: on a selection of megabytes that takes a
		// while, but the next key sees their change.
		return m.applyPlugin(<-ch)
	}
	select {
	case r := <-ch:
		return m.applyPlugin(r)
	case <-time.After(wait):
		m.busy = name
		return func() tea.Msg { return pluginDone{result: <-ch, b: b, version: version, host: host} }
	}
}

func (m *Model) pluginDone(d pluginDone) tea.Cmd {
	if d.host != m.host {
		return nil // the config was reloaded since
	}
	m.busy = ""
	if d.b != m.b || d.version != m.b.ed.Version() {
		m.fail("a slow plugin's answer was dropped: the text changed or another buffer is shown")
		return nil
	}
	cmd := m.applyPlugin(d.result)
	m.scroll()
	return cmd
}

// applyPlugin performs a plugin's effects in order, stopping at the first
// that fails. Its edits become one undo step. Commands that :-lines
// started are returned.
func (m *Model) applyPlugin(r config.Result) tea.Cmd {
	if r.Err != nil {
		m.fail("plugin " + oneLine(r.Err.Error()))
		return nil
	}
	var cmds []tea.Cmd
	for _, eff := range r.Effects {
		var err error
		switch eff := eff.(type) {
		case config.Edit:
			err = m.b.ed.ApplyEdits(eff.Edits)
		case config.Select:
			err = m.b.ed.SelectRanges(eff.Ranges)
		case config.Notify:
			m.message, m.isError = eff.Message, false
		case config.Run:
			if eff.Plugin != nil { // a command of the config's own
				cmds = append(cmds, m.callPluginWith(editor.CallPlugin{Plugin: eff.Plugin, Ctx: editor.Ctx{Count: 1}}, nil))
				break
			}
			if pc, ok := m.pluginCommands[eff.Command]; ok {
				cmds = append(cmds, m.callPluginCommand(pc, eff.Args))
				break
			}
			if cmd, ok := editor.CommandByName(eff.Command); ok && len(eff.Args) == 0 {
				m.b.ed.Execute(cmd, editor.Ctx{Count: 1})
				cmds = append(cmds, m.effects())
				break
			}
			if !isCommand(eff.Command) {
				err = fmt.Errorf("there is no command %q%s", eff.Command, didYouMean(eff.Command, commandNames()))
				break
			}
			if !m.b.ed.Mode().Insert {
				m.b.ed.Commit() // the command may show another buffer
			}
			cmds = append(cmds, m.runArgs(eff.Command, eff.Args))
			if m.isError {
				err = errors.New(m.message)
			}
		case config.Pick:
			m.openPick(eff)
		case config.Panel:
			m.showPanel(eff)
		case config.StyledPanel:
			m.showStyledPanel(eff)
		case config.Debug:
			var cmd tea.Cmd
			if cmd, err = m.debugEffect(eff); err == nil {
				cmds = append(cmds, cmd)
			}
		case config.Enter:
			switch ed := m.b.ed; {
			case !ed.HasMode(eff.Mode):
				err = fmt.Errorf("there is no mode %q: bind keys in it first", eff.Mode)
			case slices.Contains([]string{"normal", "select", "insert"}, eff.Mode):
				ed.ResetMode(eff.Mode)
			default:
				ed.PushMode(eff.Mode)
			}
		case config.Spawn:
			cmds = append(cmds, m.spawn(eff))
		case config.Request:
			cmds = append(cmds, m.request(eff))
		}
		if err != nil {
			m.fail("plugin: " + err.Error())
			break
		}
	}
	if !m.b.ed.Mode().Insert {
		m.b.ed.Commit()
	}
	return tea.Batch(cmds...)
}

// oneLine shortens a message to its first line, for the status line.
func oneLine(s string) string {
	first, rest, found := strings.Cut(s, "\n")
	if found && strings.TrimSpace(rest) != "" {
		return first + " …"
	}
	return first
}

// pushSettings gives running servers the settings the config now has for
// them, with workspace/didChangeConfiguration, when they changed.
func (m *Model) pushSettings() {
	for _, srv := range m.servers {
		for _, cfg := range m.serverConfigs {
			if cfg.Name != srv.cfg.Name || reflect.DeepEqual(cfg.Settings, srv.cfg.Settings) {
				continue
			}
			srv.cfg.Settings = cfg.Settings
			if srv.client != nil {
				srv.client.UpdateSettings(cfg.Settings)
			}
		}
	}
}

// pickChoice is a plugin's choice in a picker; a branch's children are
// asked for when it is opened.
type pickChoice struct{ run, children *config.Plugin }

// pickItems makes picker items of a plugin's choices, branches lazy.
func pickItems(choices []config.Choice) []picker.Item {
	items := make([]picker.Item, len(choices))
	for i, c := range choices {
		items[i] = picker.Item{Label: c.Label, Value: &pickChoice{c.Run, c.Children}, Depth: c.Depth, Lazy: c.Children != nil}
	}
	return items
}

// pickChildren is the answer of a branch's children.
type pickChildren struct {
	parent *pickChoice
	result config.Choices
	host   *config.Host
}

// expandChoice asks a branch for its children, off the update loop.
func (m *Model) expandChoice(c *pickChoice) tea.Cmd {
	if c.children == nil || m.host == nil || m.stillBusy() {
		return nil
	}
	snap := config.Snapshot{Text: m.b.ed.Text(), Selection: m.b.ed.Selection(), Mode: m.b.ed.Mode().Name, Count: 1, Path: m.b.path}
	host := m.host
	ch := host.Children(c.children, snap)
	return func() tea.Msg { return pickChildren{parent: c, result: <-ch, host: host} }
}

// pickChildrenShown puts a branch's children below it, if its picker is
// still open.
func (m *Model) pickChildrenShown(msg pickChildren) {
	if msg.host != m.host || m.picker == nil || m.pickerKind != "pick" {
		return
	}
	if msg.result.Err != nil {
		m.fail("plugin " + oneLine(msg.result.Err.Error()))
		m.picker.AddChildren(msg.parent, nil) // a leaf, rather than asking again
		return
	}
	m.picker.AddChildren(msg.parent, pickItems(msg.result.Choices))
}

// openPick shows a plugin's choices, as a tree when any is nested.
func (m *Model) openPick(p config.Pick) {
	m.closePicker()
	title := p.Title
	if title == "" {
		title = "Choose"
	}
	m.picker, m.pickerKind = picker.New(title), "pick"
	m.picker.Ordered = true
	for _, c := range p.Choices {
		m.picker.Tree = m.picker.Tree || c.Depth > 0 || c.Children != nil
	}
	m.picker.SetItems(pickItems(p.Choices))
}

// hookEvent is an event that happened to a buffer, for hang.On.
type hookEvent struct {
	name string
	b    *buffer
}

// queueEvent notes an event for the config's hooks, unless hooks are
// running: a hook that writes does not set off the save hooks again.
func (m *Model) queueEvent(name string, b *buffer) {
	if len(m.hooks[name]) > 0 && !m.inHook {
		m.events = append(m.events, hookEvent{name, b})
	}
}

// syncHooks notices files shown for the first time and runs the hooks of
// the events since the last message, each on its buffer.
func (m *Model) syncHooks() tea.Cmd {
	if b := m.b; b != nil && b.path != "" && b.term == nil && !b.announced {
		b.announced = true
		m.queueEvent("open", b)
	}
	if len(m.events) == 0 {
		return nil
	}
	events := m.events
	m.events = nil
	m.inHook = true
	defer func() { m.inHook = false }()
	var cmds []tea.Cmd
	for _, e := range events {
		if m.bufferIndex(e.b) < 0 {
			continue // closed since
		}
		for _, p := range m.hooks[e.name] {
			m.on(e.b, func() {
				cmds = append(cmds, m.callPlugin(editor.CallPlugin{Plugin: p, Ctx: editor.Ctx{Count: 1}}))
			})
		}
	}
	return tea.Batch(cmds...)
}

// answered is the answer to a plugin's Spawn or Request: done is called
// with it.
type answered struct {
	done   *config.Plugin
	answer any
	b      *buffer
	host   *config.Host
}

// spawn runs a plugin's program in the background, in the workspace's
// folder unless it names one; its done function is called with the
// output when it ends.
func (m *Model) spawn(s config.Spawn) tea.Cmd {
	b, host, dir, ctx := m.b, m.host, m.opts.Root, m.pluginContext()
	if s.Dir != "" {
		dir = s.Dir
	}
	return func() tea.Msg {
		cmd := exec.CommandContext(ctx, s.Command[0], s.Command[1:]...)
		cmd.WaitDelay = time.Second // output pipes of children left behind
		ownGroup(cmd)
		cmd.Dir = dir
		if len(s.Env) > 0 {
			cmd.Env = append(os.Environ(), s.Env...)
		}
		cmd.Stdin = strings.NewReader(s.Input)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		out := &config.Output{}
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				out.Code = exit.ExitCode()
			} else {
				out.Code = -1
				stderr.WriteString(err.Error())
			}
		}
		out.Stdout, out.Stderr = stdout.String(), stderr.String()
		return answered{s.Done, out, b, host}
	}
}

// maxResponse is the most of a response body a plugin gets.
const maxResponse = 16 << 20

// request sends a plugin's HTTP request in the background; its done
// function is called with the response.
func (m *Model) request(r config.Request) tea.Cmd {
	b, host, ctx := m.b, m.host, m.pluginContext()
	return func() tea.Msg {
		resp := &config.Response{}
		req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, strings.NewReader(r.Body))
		if err == nil {
			for k, v := range r.Headers {
				req.Header.Set(k, v)
			}
			client := http.Client{Timeout: time.Minute}
			var res *http.Response
			if res, err = client.Do(req); err == nil {
				defer res.Body.Close()
				var body []byte
				body, err = io.ReadAll(io.LimitReader(res.Body, maxResponse))
				resp.Status, resp.Body = res.StatusCode, string(body)
				resp.Headers = map[string]string{}
				for k, v := range res.Header {
					resp.Headers[strings.ToLower(k)] = strings.Join(v, ", ")
				}
			}
		}
		if err != nil {
			resp.Error = err.Error()
		}
		return answered{r.Done, resp, b, host}
	}
}

// answeredPlugin calls the done function of a Spawn or Request on the
// buffer that started it, unless the config was reloaded or the buffer
// closed.
func (m *Model) answeredPlugin(a answered) tea.Cmd {
	if a.host != m.host || m.bufferIndex(a.b) < 0 {
		return nil
	}
	var cmd tea.Cmd
	m.on(a.b, func() {
		cmd = m.callPluginWith(editor.CallPlugin{Plugin: a.done, Ctx: editor.Ctx{Count: 1}}, a.answer)
	})
	m.scroll()
	return cmd
}

// showPanel shows a plugin's text in a read-only buffer titled [title],
// in a window below the focused one unless one shows it; the focus stays.
func (m *Model) showPanel(p config.Panel) {
	b := m.panelBuffer(p.Title, p.Text)
	b.hl, b.panelRuns = syntax.Highlights{Version: b.ed.Version()}, nil
}

// showStyledPanel shows a plugin's lines as showPanel shows text, each
// piece in its class's color; enter on a line runs its function.
func (m *Model) showStyledPanel(p config.StyledPanel) {
	var sb strings.Builder
	var spans []syntax.Span
	runs := make([]*config.Plugin, len(p.Lines))
	for i, l := range p.Lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		for _, pc := range l.Pieces {
			if pc.Class != syntax.None && pc.Text != "" {
				spans = append(spans, syntax.Span{From: sb.Len(), To: sb.Len() + len(pc.Text), Class: pc.Class})
			}
			sb.WriteString(pc.Text)
		}
		runs[i] = l.Run
	}
	b := m.panelBuffer(p.Title, sb.String())
	b.hl, b.panelRuns = syntax.Highlights{Version: b.ed.Version(), Spans: spans}, runs
}

// choosePanelLine runs the function of the styled panel's line under the
// cursor in the window the panel was shown from, focusing it, as
// choosing in a picker runs in the window behind it.
func (m *Model) choosePanelLine() tea.Cmd {
	b := m.b
	line := b.ed.Text().ByteToLine(b.ed.Selection().PrimaryRange().Cursor(b.ed.Text()))
	if line >= len(b.panelRuns) {
		return nil
	}
	run := b.panelRuns[line]
	target := b.panelFrom
	if target == nil || !slices.Contains(m.windows(), target) || target.b == b {
		target = nil
		for _, w := range m.windows() {
			if w.b != b {
				target = w
				break
			}
		}
	}
	if target != nil {
		m.focus(target)
	}
	return m.callPlugin(editor.CallPlugin{Plugin: run, Ctx: editor.Ctx{Count: 1}})
}

// panelBuffer is the panel titled [title], made or given text, and shown.
func (m *Model) panelBuffer(name, txt string) *buffer {
	p := config.Panel{Title: name, Text: txt}
	title := "[" + p.Title + "]"
	var b *buffer
	for _, o := range m.bufs {
		if o.panel && o.title == title {
			b = o
		}
	}
	if b == nil {
		b = m.addBuffer("", p.Text)
		b.ed.ReadOnly, b.title, b.panel = true, title, true
	} else if old := b.ed.Text(); old.String() != p.Text {
		writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: 0, To: old.Len(), Text: p.Text}}) })
		b.ed.Commit()
		b.saved = b.ed.Revision()
	}
	if m.win.b != b {
		b.panelFrom = m.win
	}
	if !m.visible(b) {
		// A new pane takes the focus, unless it opens while keys are
		// being typed into another, where they would land in the pane.
		focused, current := m.win, m.b
		m.split(false)
		m.showOnly(b)
		if current.ed.Mode().Insert {
			m.focus(focused)
			m.b = current
		}
	}
	return b
}

// pluginContext is the context of the config's background work: reloading
// the config or closing hang cancels it, which stops the programs plugins
// spawned and their requests.
func (m *Model) pluginContext() context.Context {
	if m.pluginCtx == nil {
		m.pluginCtx, m.pluginStop = context.WithCancel(context.Background())
	}
	return m.pluginCtx
}

// stopPluginWork stops the programs and requests plugins started.
func (m *Model) stopPluginWork() {
	if m.pluginStop != nil {
		m.pluginStop()
		m.pluginCtx, m.pluginStop = nil, nil
	}
}

// Overrides change what the config sets: they come from the environment
// and the command line, and apply after the config each time it loads,
// so they win over it.
type Overrides struct {
	// Theme names a built-in theme.
	Theme string
	// Set are options as "name=value", the value as :set takes it.
	Set []string
	// Unserve names language servers not to run.
	Unserve []string
}

// applyOverrides applies m.opts.Overrides after the config. What is
// wrong with them is reported as the config's errors are.
func (m *Model) applyOverrides() {
	o := m.opts.Overrides
	var errs []string
	if o.Theme != "" {
		if err := m.configTheme(config.Theme{Name: o.Theme}); err != nil {
			errs = append(errs, err.Error())
		}
	}
	for _, s := range o.Set {
		name, value, ok := strings.Cut(s, "=")
		if !ok {
			errs = append(errs, fmt.Sprintf("set %q: write name=value", s))
			continue
		}
		if err := m.setOption(strings.TrimSpace(name), strings.TrimSpace(value)); err != nil {
			errs = append(errs, "set: "+err.Error())
		}
	}
	for _, name := range o.Unserve {
		var kept []hlsp.ServerConfig
		for _, s := range m.serverConfigs {
			if s.Name != name {
				kept = append(kept, s)
			}
		}
		if len(kept) == len(m.serverConfigs) {
			names := make([]string, 0, len(m.serverConfigs))
			for _, s := range m.serverConfigs {
				names = append(names, s.Name)
			}
			errs = append(errs, "unserve: no language server is named "+name+didYouMean(name, names))
			continue
		}
		m.serverConfigs = kept
	}
	if len(errs) == 0 {
		return
	}
	if m.configErr != nil {
		errs = append([]string{m.configErr.Error()}, errs...)
	}
	m.configErr = errors.New(strings.Join(errs, "\n"))
	m.fail("overrides: " + errs[len(errs)-1])
}
