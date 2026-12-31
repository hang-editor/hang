package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/dap"
	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/proc"
)

// Debugger is a debug adapter and how to launch a program with it.
type Debugger struct {
	dap.Config
	// Files are the extensions of the files it debugs, as ".py".
	Files []string
	// Launch are the launch request's arguments; in strings, {file} is
	// the program's absolute path and {dir} its folder.
	Launch map[string]any
	// NeedsProgram says the program is a built one that :debug-start must
	// name, not the source file shown.
	NeedsProgram bool
	// TestLaunch, when set, are the launch arguments :debug-test sends to
	// run one test, {test} being its name; without them the debugger
	// cannot run single tests.
	TestLaunch map[string]any
	// Check, when set, is a command that fails when the debugger is not
	// installed, for debuggers that are a package of an interpreter
	// (debugpy); Missing then says how to install it.
	Check   []string
	Missing string
	// Fallback, when set, is the command used when Command's program is
	// not installed (macOS has lldb-dap only through xcrun).
	Fallback []string
}

// installed returns d with the command that is installed, its own or
// its fallback, or false.
func (d Debugger) installed() (Debugger, bool) {
	if _, err := proc.LookPath(d.Command[0]); err == nil {
		return d, true
	}
	if len(d.Fallback) > 0 {
		if _, err := proc.LookPath(d.Fallback[0]); err == nil {
			d.Command = d.Fallback
			return d, true
		}
	}
	return d, false
}

// DefaultDebuggers are the debuggers hang knows, used when installed:
// Delve for Go, as Helix's, and lldb-dap for the languages LLVM compiles.
func DefaultDebuggers() []Debugger {
	return []Debugger{
		{Config: dap.Config{Name: "dlv", Command: []string{"dlv", "dap"}, PortArg: "-l 127.0.0.1:{}"},
			Files: []string{".go"}, Launch: map[string]any{"mode": "debug", "program": "{dir}", "outputMode": "remote"},
			TestLaunch: map[string]any{"mode": "test", "program": "{dir}", "args": []any{"-test.run", "^{test}$"}, "outputMode": "remote"}},
		{Config: dap.Config{Name: "debugpy", Command: []string{"python3", "-m", "debugpy.adapter"}},
			Files: []string{".py"},
			// The program in a terminal of hang's, so it can read input.
			Launch:     map[string]any{"program": "{file}", "cwd": "{dir}", "console": "integratedTerminal"},
			TestLaunch: map[string]any{"module": "pytest", "args": []any{"{file}", "-k", "{test}"}, "cwd": "{dir}", "console": "integratedTerminal"},
			Check:      []string{"python3", "-c", "import debugpy"}, Missing: "python3 -m pip install debugpy"},
		// zirric dap (v0.2.2 on) finds the project from the file; a test
		// is its short name with its file.
		{Config: dap.Config{Name: "zirric", Command: []string{"zirric", "dap"}},
			Files: []string{".zirr"}, Launch: map[string]any{"program": "{file}"},
			TestLaunch: map[string]any{"test": "{test}", "file": "{file}"}},
		{Config: dap.Config{Name: "lldb-dap", Command: []string{"lldb-dap"}},
			Files:  []string{".c", ".cc", ".cpp", ".h", ".hpp", ".rs", ".zig", ".swift"},
			Launch: map[string]any{"program": "{file}"}, NeedsProgram: true, Fallback: lldbFallback()},
		// js-debug runs each program in a child session it asks for.
		{Config: dap.Config{Name: "js-debug", Command: []string{"js-debug-adapter"}, PortArg: "{} 127.0.0.1"},
			Files:  []string{".js", ".mjs", ".cjs", ".ts", ".mts", ".cts"},
			Launch: map[string]any{"type": "pwa-node", "program": "{file}", "cwd": "{dir}", "console": "integratedTerminal"}},
	}
}

// debugWait is how long a debug request may take; debugLaunchWait how
// long starting may, which includes building the program (Delve's first
// build of a program recompiles the standard library without
// optimizations).
const (
	debugWait       = 10 * time.Second
	debugLaunchWait = 2 * time.Minute
)

// lastDebug is what was debugged last, for :debug-restart.
type lastDebug struct {
	d       Debugger
	program string
}

// debugSession is a running debug session.
type debugSession struct {
	client *dap.Client
	name   string
	// thread is the thread that stopped last; stopped tells whether the
	// program is stopped, at stopPath and stopLine (from 0).
	thread  int
	stopped bool
	// stops counts the stops, so answers about an earlier one are known.
	stops    int
	stopPath string
	stopLine int
	// locals are the values of the stopped frame's variables by name,
	// shown inline (inlinevalues.go).
	locals map[string]string
	// frame is the frame :debug-variables shows: where the program
	// stopped, or one :debug-frames chose; -1 while it runs.
	frame  int
	output strings.Builder
	// filters are the kinds of exceptions the adapter can stop at, and
	// exceptions those it stops at.
	filters    []dap.ExceptionFilter
	exceptions []string
	// sent are the breakpoint lines the adapter has, by file.
	sent map[string][]editor.Breakpoint
	// terminals are programs the adapter asked to run in a terminal, to
	// be shown.
	terminals chan *terminal
	// unverified are the breakpoint lines (from 0) where the program will
	// not stop, by file, saying why: the adapter could not set them, or
	// set them on another line. ids find a breakpoint the adapter later
	// reports on.
	unverified map[string]map[int]string
	ids        map[int]breakpointAt
	// asked are the child sessions the adapter asks for (startDebugging),
	// as js-debug does for each program it runs. A child runs in its
	// parent's adapter; children are the ones running, and ended says a
	// session is over.
	asked    chan dap.StartDebuggingArgs
	parent   *debugSession
	children []*debugSession
	ended    bool
}

// newSession is a session on c, whose requests for children arrive on
// asked.
func newSession(c *dap.Client, name string, terminals chan *terminal, asked chan dap.StartDebuggingArgs) *debugSession {
	return &debugSession{client: c, name: name, stopLine: -1, frame: -1, sent: map[string][]editor.Breakpoint{}, terminals: terminals, asked: asked}
}

// askChildren is a startDebugging handler that hands the request to the
// session's listener; it does not wait, since the adapter waits for the
// answer before it goes on.
func askChildren(asked chan dap.StartDebuggingArgs) func(dap.StartDebuggingArgs) error {
	return func(a dap.StartDebuggingArgs) error {
		select {
		case asked <- a:
			return nil
		default:
			return fmt.Errorf("hang is still starting the child sessions asked for before")
		}
	}
}

// root is the session the user started, of which s is a child or s.
func (s *debugSession) root() *debugSession {
	for s.parent != nil {
		s = s.parent
	}
	return s
}

// tree is the session and its children, theirs included.
func (s *debugSession) tree() []*debugSession {
	out := []*debugSession{s}
	for _, c := range s.children {
		out = append(out, c.tree()...)
	}
	return out
}

// ours reports whether s is a running session of the current debugging.
func (m *Model) ours(s *debugSession) bool {
	return m.debug != nil && s != nil && !s.ended && s.root() == m.debug.root()
}

// breakpointAt is a breakpoint's file and line (from 0).
type breakpointAt struct {
	path string
	line int
}

// setBreakpointsAnswered records the adapter's answer to setBreakpoints
// for path, where lines were sent; it returns what it could not set, for
// the message.
func (s *debugSession) setBreakpointsAnswered(path string, lines []editor.Breakpoint, answers []dap.Breakpoint) string {
	if s.unverified == nil {
		s.unverified, s.ids = map[string]map[int]string{}, map[int]breakpointAt{}
	}
	for id, at := range s.ids {
		if at.path == path {
			delete(s.ids, id)
		}
	}
	old := s.unverified[path]
	delete(s.unverified, path)
	var news []string
	for i, a := range answers {
		if i >= len(lines) {
			break
		}
		line := lines[i].Line
		s.ids[a.ID] = breakpointAt{path, line} // debugpy counts from 0
		says := unverifiedSays(line, a)
		if says == "" {
			continue
		}
		if s.unverified[path] == nil {
			s.unverified[path] = map[int]string{}
		}
		s.unverified[path][line] = says
		if old[line] != says {
			news = append(news, says)
		}
	}
	return strings.Join(news, "; ")
}

// unverifiedSays says why the program will not stop at a breakpoint on
// line, as the adapter answered it, or nothing when it will.
func unverifiedSays(line int, a dap.Breakpoint) string {
	switch {
	case !a.Verified:
		out := fmt.Sprintf("the breakpoint at line %d is not set", line+1)
		if a.Message != "" {
			out += ": " + oneLine(a.Message)
		}
		return out
	case a.Line > 0 && a.Line-1 != line:
		// debugpy moves one on an empty line or a comment.
		return fmt.Sprintf("the breakpoint at line %d stops at line %d instead", line+1, a.Line)
	}
	return ""
}

// breakpointChanged takes a breakpoint event: the adapter verified a
// breakpoint later, or gave up on it.
func (s *debugSession) breakpointChanged(body dap.BreakpointEvent) string {
	at, ok := s.ids[body.Breakpoint.ID]
	if !ok || body.Reason == "removed" {
		return ""
	}
	says := unverifiedSays(at.line, body.Breakpoint)
	if says == "" {
		delete(s.unverified[at.path], at.line)
		return ""
	}
	if s.unverified[at.path] == nil {
		s.unverified[at.path] = map[int]string{}
	}
	s.unverified[at.path][at.line] = says
	return says
}

// isUnverified reports whether a buffer's breakpoint on line could not be
// set by the debugger.
func (m *Model) isUnverified(b *buffer, line int) bool {
	s := m.debug
	if s == nil || len(s.unverified) == 0 || b.path == "" {
		return false
	}
	abs, err := filepath.Abs(b.path)
	if err != nil {
		return false
	}
	_, ok := s.unverified[abs][line]
	return ok
}

type debugBreakpointsSet struct {
	s       *debugSession
	path    string
	lines   []editor.Breakpoint
	answers []dap.Breakpoint
	err     error
}

func (m *Model) debugBreakpointsSetShown(msg debugBreakpointsSet) {
	switch {
	case !m.ours(msg.s):
	case msg.err != nil:
		m.fail("debug: " + oneLine(msg.err.Error()))
	case slices.Equal(msg.s.sent[msg.path], msg.lines):
		if says := msg.s.setBreakpointsAnswered(msg.path, msg.lines, msg.answers); says != "" {
			m.debugNote(msg.s, says)
		}
	}
}

type (
	debugStarted struct {
		s     *debugSession
		early []dap.Event
		err   error
		// notSet says which breakpoints the adapter could not set.
		notSet string
	}
	debugEvent struct {
		s  *debugSession
		ev dap.Event
		ok bool
	}
	debugStopped struct {
		s      *debugSession
		reason string
		frame  *dap.StackFrame
		err    error
		// detail says what the exception it stopped at is.
		detail string
	}
	debugDone struct {
		what string
		err  error
	}
)

// debuggers are the built-in debuggers and the config's, which replace
// those of their name; a later one of a name replaces an earlier.
func (m *Model) debuggers() []Debugger {
	var out []Debugger
	for _, d := range append(slices.Clone(m.opts.Debuggers), m.configDebuggers...) {
		out = slices.DeleteFunc(out, func(o Debugger) bool { return o.Name == d.Name })
		if t, ok := m.debugTests[d.Name]; ok {
			d.TestLaunch = t
		}
		out = append(out, d)
	}
	return out
}

// debuggerFor is the debugger of a file, by its extension: the config's
// before the built-in ones, the last added first.
func (m *Model) debuggerFor(path string) (Debugger, bool) {
	ext := filepath.Ext(path)
	ds := m.debuggers()
	for i := len(ds) - 1; i >= 0; i-- {
		if slices.Contains(ds[i].Files, ext) {
			return ds[i], true
		}
	}
	return Debugger{}, false
}

// debuggerNamed is the debugger of a name, the config's before the
// built-in ones.
func (m *Model) debuggerNamed(name string) (Debugger, bool) {
	ds := m.debuggers()
	for i := len(ds) - 1; i >= 0; i-- {
		if ds[i].Name == name {
			return ds[i], true
		}
	}
	return Debugger{}, false
}

// fillLaunch puts the program's path into a launch template.
func fillLaunch(v any, file string) any {
	return fillStrings(v, strings.NewReplacer("{file}", file, "{dir}", filepath.Dir(file)))
}

// fillStrings replaces the placeholders in the strings of launch
// arguments.
func fillStrings(v any, r *strings.Replacer) any {
	switch v := v.(type) {
	case string:
		return r.Replace(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = fillStrings(e, r)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = fillStrings(e, r)
		}
		return out
	}
	return v
}

// breakpointsByFile are the breakpoints of the open files.
func (m *Model) breakpointsByFile() map[string][]editor.Breakpoint {
	out := map[string][]editor.Breakpoint{}
	for _, b := range m.bufs {
		if b.path == "" {
			continue
		}
		if abs, err := filepath.Abs(b.path); err == nil && b.ed.HasBreakpoints() {
			out[abs] = b.ed.BreakpointList()
		}
	}
	return out
}

func sourceBreakpoints(bps []editor.Breakpoint) []dap.SourceBreakpoint {
	out := make([]dap.SourceBreakpoint, len(bps))
	for i, b := range bps {
		out[i] = dap.SourceBreakpoint{Line: b.Line + 1, Condition: b.Condition, LogMessage: b.Log, HitCondition: b.Hits}
	}
	return out
}

// debugCondition is :debug-condition, :debug-log and :debug-hits: the
// breakpoint on each cursor's line, set where there is none, stops only
// when the condition holds, logs the message instead of stopping, or
// stops only at the hits given; an empty argument takes that away.
func (m *Model) debugCondition(name, arg string) {
	arg = strings.TrimSpace(arg)
	line := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()))
	old, _ := m.b.ed.BreakpointOn(line)
	cond, log, hits := old.Condition, old.Log, old.Hits
	switch name {
	case "debug-condition":
		cond = arg
	case "debug-log":
		log = arg
	case "debug-hits":
		hits = arg
	}
	m.b.ed.SetBreakpointCondition(cond, log, hits)
	m.message = breakpointSays(editor.Breakpoint{Condition: cond, Log: log, Hits: hits})
}

// breakpointSays says what a breakpoint does: "the breakpoint logs x
// when y, from the 3rd hit".
func breakpointSays(b editor.Breakpoint) string {
	what := "stops"
	if b.Log != "" {
		what = "logs " + b.Log
	}
	var when []string
	if b.Condition != "" {
		when = append(when, "when "+b.Condition)
	}
	if b.Hits != "" {
		when = append(when, "at hit "+b.Hits)
	}
	switch {
	case len(when) > 0:
		return "the breakpoint " + what + " " + strings.Join(when, ", ")
	case b.Log != "":
		return "the breakpoint " + what + " instead of stopping"
	}
	return "the breakpoint stops always"
}

// debugStart is :debug-start: it launches the program (the shown file
// unless named) with the debugger of its kind, the breakpoints set.
func (m *Model) debugStart(arg string) tea.Cmd {
	m.backToFile()
	d, abs, ok := m.debuggerToStart(arg)
	if !ok {
		return nil
	}
	return m.launchDebug(d, abs)
}

// debugTest is :debug-test: it debugs one test, the one named or the
// test function around the cursor, with the debugger of the file shown.
func (m *Model) debugTest(name string) tea.Cmd {
	m.backToFile()
	name = strings.TrimSpace(name)
	if name == "" {
		t := m.b.ed.Text()
		var ok bool
		if name, ok = m.b.ed.TestAt(m.b.ed.Selection().PrimaryRange().Cursor(t)); !ok {
			m.fail("no test around the cursor; :debug-test TestName names one")
			return nil
		}
	}
	d, abs, ok := m.debuggerToStart("")
	if !ok {
		return nil
	}
	if d.TestLaunch == nil {
		m.fail(d.Name + " cannot run a single test")
		return nil
	}
	d.Launch = fillStrings(d.TestLaunch, strings.NewReplacer("{test}", name)).(map[string]any)
	return m.launchDebug(d, abs)
}

// debuggerToStart finds the debugger for :debug-start's program (the
// file shown unless named) and checks it can start.
func (m *Model) debuggerToStart(arg string) (Debugger, string, bool) {
	if m.debug != nil || m.debugStarting != nil {
		m.fail("a debug session is running; :debug-stop ends it")
		return Debugger{}, "", false
	}
	// The debugger of the program named, else of the file shown.
	d, ok := m.debuggerFor(arg)
	if !ok || arg == "" {
		d, ok = m.debuggerFor(m.b.path)
	}
	if !ok {
		name := filepath.Base(m.b.path)
		if arg != "" {
			name = filepath.Base(arg)
		}
		m.fail("no debugger for " + name + " files")
		return Debugger{}, "", false
	}
	d, ok = d.installed()
	if !ok {
		m.fail(d.Command[0] + " is not installed; it debugs " + strings.Join(d.Files, " ") + " files")
		return Debugger{}, "", false
	}
	program := arg
	if program == "" && d.NeedsProgram {
		m.fail(d.Name + " debugs a built program: :debug-start path/to/program")
		return Debugger{}, "", false
	}
	if program == "" {
		program = m.b.path
	}
	abs, err := filepath.Abs(program)
	if err != nil {
		m.fail(err.Error())
		return Debugger{}, "", false
	}
	return d, abs, true
}

// debugRestart is :debug-restart: the last program debugged starts again
// with its debugger, ending its session if it still runs.
func (m *Model) debugRestart() tea.Cmd {
	last := m.lastDebug
	if last == nil {
		m.fail("nothing was debugged yet; :debug-start starts")
		return nil
	}
	if m.debugStarting != nil {
		go m.debugStarting.stop()
		m.debugStarting = nil
	}
	if m.debug != nil {
		m.endDebug("")
	}
	return m.launchDebug(last.d, last.program)
}

// launchDebug starts debugging program with d, and says what may hold it
// up when starting takes long.
func (m *Model) launchDebug(d Debugger, abs string) tea.Cmd {
	start := m.startDebugger(d, abs)
	starting := m.debugStarting
	return tea.Batch(start, tea.Tick(debugSlowAfter, func(time.Time) tea.Msg {
		return debugSlow{starting: starting, name: d.Name, devMode: developerMode()}
	}))
}

// debugSlowAfter is when a debugger still starting gets a message saying
// what may hold it up.
const debugSlowAfter = 15 * time.Second

// debugSlow says a debugger is still starting; devMode is macOS's
// Developer Mode status ("" elsewhere or unknown).
type debugSlow struct {
	starting *startingDebug
	name     string
	devMode  string
}

// developerMode reads whether macOS's Developer Mode is on, which lets
// debuggers control programs without asking: "enabled", "disabled" or
// "" when unknown.
func developerMode() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	out, err := exec.Command("DevToolsSecurity", "-status").CombinedOutput()
	switch {
	case err != nil:
		return ""
	case strings.Contains(string(out), "disabled"):
		return "disabled"
	case strings.Contains(string(out), "enabled"):
		return "enabled"
	}
	return ""
}

// debugSlowShown tells why starting may take long, if it still does.
func (m *Model) debugSlowShown(msg debugSlow) {
	if m.debugStarting == nil || m.debugStarting != msg.starting {
		return // started, failed or stopped meanwhile
	}
	switch msg.devMode {
	case "disabled":
		m.message = "still starting " + msg.name + ": macOS may be asking to allow debugging; Developer Mode is off (sudo DevToolsSecurity -enable turns it on). :debug-stop gives up"
	default:
		m.message = "still starting " + msg.name + " (a first build can take minutes); :debug-stop gives up"
	}
}

// startDebugger starts the session in the background.
func (m *Model) startDebugger(d Debugger, abs string) tea.Cmd {
	m.lastDebug = &lastDebug{d, abs}
	args, _ := fillLaunch(d.Launch, abs).(map[string]any)
	if d.Dir == "" {
		d.Dir = filepath.Dir(abs) // where Delve builds, for one
	}
	terminals := make(chan *terminal, 4)
	d.Config.RunInTerminal = debugTerminal(terminals, m.terminalSize())
	asked := make(chan dap.StartDebuggingArgs, 4)
	d.Config.StartDebugging = askChildren(asked)
	bps := m.breakpointsByFile()
	choice := m.exceptionChoice
	m.message = "starting " + d.Name + "…"
	ctx, cancel := context.WithTimeout(context.Background(), debugLaunchWait)
	starting := &startingDebug{cancel: cancel}
	m.debugStarting = starting // quitting while it starts stops it
	return func() tea.Msg {
		defer cancel()
		if len(d.Check) > 0 {
			if err := exec.CommandContext(ctx, d.Check[0], d.Check[1:]...).Run(); err != nil {
				return debugStarted{err: fmt.Errorf("%s is not installed (%s)", d.Name, d.Missing)}
			}
		}
		c, err := dap.Start(d.Config)
		if err != nil {
			return debugStarted{err: err}
		}
		starting.set(c)
		s := newSession(c, d.Name, terminals, asked)
		var early []dap.Event
		fail := func(err error) tea.Msg {
			// What the adapter printed while failing says why.
			drain := time.After(200 * time.Millisecond)
		collect:
			for {
				select {
				case ev, ok := <-c.Events():
					if !ok {
						break collect
					}
					early = append(early, ev)
				case <-drain:
					break collect
				}
			}
			go c.Close()
			go stopTerminals(terminals)
			return debugStarted{err: err, early: early}
		}
		notSet, err := s.setUp(ctx, "launch", args, bps, choice, &early)
		if err != nil {
			return fail(err)
		}
		return debugStarted{s: s, early: early, notSet: notSet}
	}
}

// setUp initializes a session's adapter, launches or attaches (request)
// with args, and sets the breakpoints and exception filters. Events that
// come meanwhile are added to early. It returns what breakpoints could
// not be set, for the message.
func (s *debugSession) setUp(ctx context.Context, request string, args map[string]any, bps map[string][]editor.Breakpoint, choice *[]string, early *[]dap.Event) (string, error) {
	c := s.client
	if err := c.Initialize(ctx); err != nil {
		return "", err
	}
	// Launch, and set the breakpoints once the adapter is initialized:
	// some adapters answer launch only after configurationDone.
	start := c.Launch
	if request == "attach" {
		start = c.Attach
	}
	waitLaunch := start(ctx, args) // sent before the breakpoints
	launched := make(chan error, 1)
	go func() { launched <- waitLaunch() }()
	launchDone := false
wait:
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				return "", fmt.Errorf("debug adapter %s exited", s.name)
			}
			if ev.Name == "initialized" {
				break wait
			}
			*early = append(*early, ev)
		case err := <-launched:
			if err != nil {
				return "", err
			}
			launchDone = true
		case <-ctx.Done():
			return "", fmt.Errorf("debug adapter %s did not get ready", s.name)
		}
	}
	var notSet []string
	for path, lines := range bps {
		answers, err := c.SetBreakpoints(ctx, path, sourceBreakpoints(lines))
		if err != nil {
			return "", err
		}
		s.sent[path] = lines
		if says := s.setBreakpointsAnswered(path, lines, answers); says != "" {
			notSet = append(notSet, says)
		}
	}
	if fs := c.Capabilities.ExceptionBreakpointFilters; len(fs) > 0 {
		s.filters, s.exceptions = fs, activeFilters(fs, choice)
		if err := c.SetExceptionBreakpoints(ctx, s.exceptions); err != nil {
			return "", err
		}
	}
	if err := c.ConfigurationDone(ctx); err != nil {
		return "", err
	}
	if !launchDone {
		if err := <-launched; err != nil {
			return "", err
		}
	}
	if ctx.Err() != nil { // hang quit meanwhile
		return "", ctx.Err()
	}
	return strings.Join(notSet, "; "), nil
}

// startingDebug is a session being started: Close stops its adapter
// before hang exits.
type startingDebug struct {
	cancel func()
	mu     sync.Mutex
	client *dap.Client
}

func (s *startingDebug) set(c *dap.Client) {
	s.mu.Lock()
	s.client = c
	s.mu.Unlock()
}

// stop cancels the start and ends the adapter, waiting for it.
func (s *startingDebug) stop() {
	s.cancel()
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

// debugListen waits for the session's next event, or a program it asks
// to run in a terminal.
func debugListen(s *debugSession) tea.Cmd {
	return func() tea.Msg {
		select {
		case ev, ok := <-s.client.Events():
			return debugEvent{s, ev, ok}
		case t := <-s.terminals:
			return debugTerminalStarted{s, t}
		case a := <-s.asked:
			return debugChildAsked{s, a}
		}
	}
}

// debugChildAsked is an adapter's request for a child session.
type debugChildAsked struct {
	parent *debugSession
	args   dap.StartDebuggingArgs
}

// debugChildStarted is a child session ready, or why it is not.
type debugChildStarted struct {
	parent, child *debugSession
	early         []dap.Event
	notSet        string
	err           error
}

// startChild connects a child session to the parent's adapter and
// launches or attaches it with the configuration the adapter gave, the
// breakpoints and exception filters set as for the parent.
func (m *Model) startChild(msg debugChildAsked) tea.Cmd {
	parent := msg.parent
	bps, choice := m.breakpointsByFile(), m.exceptionChoice
	ctx, cancel := context.WithTimeout(context.Background(), debugLaunchWait)
	return tea.Batch(debugListen(parent), func() tea.Msg {
		defer cancel()
		asked := make(chan dap.StartDebuggingArgs, 4)
		c, err := parent.client.Child(askChildren(asked))
		if err != nil {
			return debugChildStarted{parent: parent, err: err}
		}
		child := newSession(c, parent.name, parent.terminals, asked)
		var early []dap.Event
		notSet, err := child.setUp(ctx, msg.args.Request, msg.args.Configuration, bps, choice, &early)
		if err != nil {
			go c.Close()
		}
		return debugChildStarted{parent: parent, child: child, early: early, notSet: notSet, err: err}
	})
}

// debugChildShown makes a started child the session the debug keys act
// on, until it ends or another stops.
func (m *Model) debugChildShown(msg debugChildStarted) tea.Cmd {
	if !m.ours(msg.parent) {
		if msg.child != nil && msg.err == nil {
			m.endLater(msg.child.end) // its parent ended meanwhile
		}
		return nil
	}
	if msg.err != nil {
		m.debugNote(msg.parent, "a child session could not start: "+oneLine(msg.err.Error()))
		return nil
	}
	child := msg.child
	child.parent = msg.parent
	msg.parent.children = append(msg.parent.children, child)
	m.debug = child
	var cmds []tea.Cmd
	if msg.notSet != "" {
		cmds = append(cmds, notSetLater(child))
	}
	for _, ev := range msg.early {
		cmds = append(cmds, m.debugEventCmd(child, ev))
	}
	return tea.Batch(append(cmds, debugListen(child))...)
}

// childEnded forgets a child session that ended, ending its own
// children; the keys act on its parent again.
func (m *Model) childEnded(s *debugSession) {
	for _, c := range s.tree() {
		c.ended = true
	}
	p := s.parent
	p.children = slices.DeleteFunc(p.children, func(c *debugSession) bool { return c == s })
	if m.debug != nil && m.debug.ended {
		m.debug = p
	}
	m.endLater(s.endTree)
}

type debugTerminalStarted struct {
	s *debugSession
	t *terminal
}

// debugTerminal answers the adapter's runInTerminal request: it starts
// the program in a terminal, which the session then shows.
func debugTerminal(out chan<- *terminal, size [2]int) func(dap.RunInTerminalArgs) (int, error) {
	return func(a dap.RunInTerminalArgs) (int, error) {
		env := os.Environ()
		for k, v := range a.Env {
			env = slices.DeleteFunc(env, func(e string) bool { return strings.HasPrefix(e, k+"=") })
			if v != nil {
				env = append(env, k+"="+*v)
			}
		}
		title := a.Title
		if title == "" {
			title = strings.Join(a.Args, " ")
		}
		t, err := runTerminal(a.Args, title, a.Cwd, env, size)
		if err != nil {
			return 0, err
		}
		select {
		case out <- t:
			return t.proc.pid(), nil
		default:
			t.stop()
			return 0, fmt.Errorf("too many programs in terminals at once")
		}
	}
}

// stopTerminals stops the terminals a session started but did not show.
func stopTerminals(ts chan *terminal) {
	for {
		select {
		case t := <-ts:
			t.stop()
		default:
			return
		}
	}
}

func (m *Model) debugTerminalShown(msg debugTerminalStarted) tea.Cmd {
	if msg.s != m.debug {
		msg.t.stop()
		return nil
	}
	if msg.s.stopped {
		// Stopped already: the terminal opens without taking the keys
		// from the stopped line.
		prev := m.win
		cmd := m.showTerminal(msg.t)
		msg.t.typing = false
		m.focus(prev)
		return tea.Batch(cmd, debugListen(msg.s))
	}
	m.message = "the program runs in a terminal; esc gives the keys back to hang"
	return tea.Batch(m.showTerminal(msg.t), debugListen(msg.s))
}

func (m *Model) debugStarted(msg debugStarted) tea.Cmd {
	m.debugStarting = nil
	if msg.err != nil {
		var out strings.Builder
		for _, ev := range msg.early {
			var body dap.OutputEvent
			if ev.Name == "output" && json.Unmarshal(ev.Body, &body) == nil && body.Category != "telemetry" {
				out.WriteString(body.Output)
			}
		}
		if out.Len() > 0 {
			m.showPanel(config.Panel{Title: "debug", Text: out.String()})
		}
		m.fail("debug: " + oneLine(msg.err.Error()) + debugHint(msg.err))
		return nil
	}
	m.debug = msg.s
	m.message = "debugging with " + msg.s.name
	var cmds []tea.Cmd
	if msg.notSet != "" {
		cmds = append(cmds, notSetLater(msg.s))
	}
	for _, ev := range msg.early {
		cmds = append(cmds, m.debugEventCmd(msg.s, ev))
	}
	return tea.Batch(append(cmds, debugListen(msg.s))...)
}

func (m *Model) debugEvent(msg debugEvent) tea.Cmd {
	s := msg.s
	if !m.ours(s) {
		return nil // a session that ended
	}
	if !msg.ok {
		if s.parent != nil {
			m.childEnded(s)
			return nil
		}
		note := s.client.ExitNote()
		m.endDebug("the debug adapter " + s.name + " exited" + note)
		if note != "" {
			m.isError = true
		}
		return nil
	}
	if msg.ev.Name == "stopped" {
		m.debug = s // the keys act on the session that stopped
	}
	cmd := m.debugEventCmd(s, msg.ev)
	if !m.ours(s) {
		return cmd
	}
	return tea.Batch(cmd, debugListen(s))
}

// debugEventCmd handles an event of the adapter.
func (m *Model) debugEventCmd(s *debugSession, ev dap.Event) tea.Cmd {
	switch ev.Name {
	case "breakpoint":
		var body dap.BreakpointEvent
		_ = json.Unmarshal(ev.Body, &body)
		if says := s.breakpointChanged(body); says != "" {
			// Said if it stays so: lldb-dap takes breakpoints back for a
			// moment while it loads the program.
			at := s.ids[body.Breakpoint.ID]
			return tea.Tick(debugNoteDelay, func(time.Time) tea.Msg { return debugNotSetDue{s, &at, says} })
		}
	case "stopped":
		var body dap.StoppedEvent
		_ = json.Unmarshal(ev.Body, &body)
		if body.ThreadID != 0 {
			s.thread = body.ThreadID
		}
		s.stopped = true
		s.stops++
		thread, reason := s.thread, body.Reason
		if reason == "" {
			reason = "stopped"
		}
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), debugWait)
			defer cancel()
			if thread == 0 {
				ts, err := s.client.Threads(ctx)
				if err != nil || len(ts) == 0 {
					return debugStopped{s: s, reason: reason, err: err}
				}
				thread = ts[0].ID
			}
			frames, err := s.client.StackTrace(ctx, thread)
			if err != nil || len(frames) == 0 {
				return debugStopped{s: s, reason: reason, err: err}
			}
			return debugStopped{s: s, reason: reason, frame: &frames[0], detail: exceptionDetail(ctx, s.client, thread, reason, body)}
		}
	case "continued":
		s.stopped, s.stopLine, s.frame = false, -1, -1
	case "output":
		var body dap.OutputEvent
		_ = json.Unmarshal(ev.Body, &body)
		if body.Category == "telemetry" {
			return nil
		}
		out := &s.root().output // one pane for the sessions of a debugging
		out.WriteString(body.Output)
		m.showPanel(config.Panel{Title: "debug", Text: out.String()})
	case "exited":
		var body dap.ExitedEvent
		_ = json.Unmarshal(ev.Body, &body)
		m.message = fmt.Sprintf("the program exited with code %d", body.ExitCode)
	case "terminated":
		if s.parent != nil { // a child: its program ended, the parent goes on
			m.childEnded(s)
			return nil
		}
		msg := m.message
		m.endDebug("")
		if msg == "" || !strings.HasPrefix(msg, "the program exited") {
			msg = "the debug session ended"
		}
		m.message = msg
	}
	return nil
}

// exceptionDetail says what the exception a thread stopped at is: the
// adapter's exceptionInfo, else the stopped event's text, else "".
func exceptionDetail(ctx context.Context, c *dap.Client, thread int, reason string, body dap.StoppedEvent) string {
	if reason != "exception" {
		return ""
	}
	if c.Capabilities.SupportsExceptionInfoRequest {
		if info, err := c.Exception(ctx, thread); err == nil && info.ExceptionID != "" {
			if info.Description == "" {
				return info.ExceptionID
			}
			return info.ExceptionID + ": " + info.Description
		}
	}
	return cmp.Or(body.Text, body.Description)
}

func (m *Model) debugStopped(msg debugStopped) tea.Cmd {
	s := msg.s
	if s != m.debug {
		return nil
	}
	if msg.err != nil || msg.frame == nil {
		m.message = "stopped (" + msg.reason + "), but where is unknown"
		if msg.err != nil {
			m.message += ": " + oneLine(msg.err.Error())
		}
		return nil
	}
	f := msg.frame
	if f.Source == nil || f.Source.Path == "" {
		m.message = fmt.Sprintf("stopped (%s) in %s, which has no source file", msg.reason, f.Name)
		return nil
	}
	b, err := m.openFile(f.Source.Path)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	m.focusSourceWindow(b)
	m.show(b)
	goToLine(b, f.Line, f.Column)
	m.scroll()
	s.stopPath, s.stopLine = f.Source.Path, f.Line-1
	if abs, err := filepath.Abs(f.Source.Path); err == nil {
		s.stopPath = abs
	}
	s.frame, s.locals = f.ID, nil
	m.message = fmt.Sprintf("stopped (%s) in %s at line %d", msg.reason, f.Name, f.Line)
	if msg.detail != "" {
		m.message += ": " + oneLine(msg.detail)
	}
	return tea.Batch(m.evalWatches(s), m.fetchLocals(s))
}

// isStopLine reports whether a buffer's line is where the program stopped.
func (m *Model) isStopLine(b *buffer, line int) bool {
	s := m.debug
	if s == nil || !s.stopped || s.stopLine != line || b.path == "" {
		return false
	}
	abs, err := filepath.Abs(b.path)
	return err == nil && abs == s.stopPath
}

// debugControl runs :debug-continue and the stepping commands.
func (m *Model) debugControl(name string) tea.Cmd {
	s := m.debug
	if s == nil {
		m.fail("no debug session; :debug-start starts one")
		return nil
	}
	if name != "debug-pause" && !s.stopped {
		m.fail("the program is running; :debug-pause stops it")
		return nil
	}
	if name == "debug-pause" && s.stopped {
		m.message = "the program is stopped already"
		return nil
	}
	c, thread := s.client, s.thread
	if thread == 0 {
		thread = 1
	}
	if name != "debug-pause" {
		s.stopped, s.stopLine = false, -1
	}
	command := map[string]string{"debug-continue": "continue", "debug-next": "next", "debug-step-in": "stepIn", "debug-step-out": "stepOut", "debug-pause": "pause"}[name]
	// Sent now, so it follows the breakpoints sent before it.
	ctx, cancel := context.WithTimeout(context.Background(), debugWait)
	wait := c.Send(ctx, command, map[string]any{"threadId": thread}, nil)
	return func() tea.Msg {
		defer cancel()
		return debugDone{name, wait()}
	}
}

// debugStop is :debug-stop: it ends the session and the program.
func (m *Model) debugStop() {
	if m.debugStarting != nil { // still starting
		go m.debugStarting.stop()
		m.debugStarting = nil
		m.message = "debugging stopped while starting"
		return
	}
	if m.debug == nil {
		m.fail("no debug session")
		return
	}
	m.endDebug("the debug session ended")
}

// endDebug forgets the session and stops its adapter in the background.
func (m *Model) endDebug(message string) {
	s := m.debug.root()
	m.debug = nil
	if message != "" {
		m.message = message
	}
	for _, c := range s.tree() {
		c.ended = true
	}
	m.endLater(s.endTree)
}

// endTree ends a session's children, then the session.
func (s *debugSession) endTree() {
	for _, c := range s.children {
		c.endTree()
	}
	s.end()
}

// end disconnects, ending the program, and stops the adapter.
func (s *debugSession) end() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = s.client.Disconnect(ctx)
	s.client.Close()
	stopTerminals(s.terminals)
}

// endLater ends a session off the update loop; closeDebug waits for it,
// so that quitting right after a session ended leaves no adapter running.
func (m *Model) endLater(end func()) {
	m.debugEnding.Add(1)
	go func() {
		defer m.debugEnding.Done()
		end()
	}()
}

// closeDebug ends any debug session before hang exits, waiting for it
// and for those ending.
func (m *Model) closeDebug() {
	defer m.debugEnding.Wait()
	if m.debugStarting != nil {
		m.debugStarting.stop()
		m.debugStarting = nil
	}
	if s := m.debug; s != nil {
		m.debug = nil
		s.root().endTree()
	}
}

// syncBreakpoints sends the adapter the breakpoints changed since the last
// time, after every update of a session.
func (m *Model) syncBreakpoints() tea.Cmd {
	if m.debug == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, s := range m.debug.root().tree() {
		cmds = append(cmds, m.syncSessionBreakpoints(s))
	}
	return tea.Batch(cmds...)
}

// syncSessionBreakpoints sends one session's adapter the breakpoints
// changed since the last time.
func (m *Model) syncSessionBreakpoints(s *debugSession) tea.Cmd {
	now := m.breakpointsByFile()
	for path := range s.sent {
		if _, ok := now[path]; !ok {
			now[path] = nil // the last breakpoint went
		}
	}
	var cmds []tea.Cmd
	for path, lines := range now {
		if slices.Equal(lines, s.sent[path]) {
			continue
		}
		s.sent[path] = lines
		if len(lines) == 0 {
			delete(s.sent, path)
		}
		// Sent now, so a command given after it comes after it.
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		var res struct {
			Breakpoints []dap.Breakpoint `json:"breakpoints"`
		}
		wait := s.client.Send(ctx, "setBreakpoints", map[string]any{"source": dap.Source{Path: path}, "breakpoints": sourceBreakpoints(lines)}, &res)
		cmds = append(cmds, func() tea.Msg {
			defer cancel()
			err := wait()
			return debugBreakpointsSet{s, path, lines, res.Breakpoints, err}
		})
	}
	return tea.Batch(cmds...)
}

// activeFilters are the exception filters to set: those chosen with
// :debug-exceptions that the adapter has, or its defaults when nothing
// was chosen.
func activeFilters(fs []dap.ExceptionFilter, choice *[]string) []string {
	out := []string{}
	for _, f := range fs {
		if choice == nil && f.Default || choice != nil && slices.Contains(*choice, f.Filter) {
			out = append(out, f.Filter)
		}
	}
	return out
}

// debugExceptions is :debug-exceptions: without arguments it says which
// exceptions the program stops at; with filter names, "all" or "none" it
// stops at those, in this session and later ones.
func (m *Model) debugExceptions(arg string) tea.Cmd {
	s := m.debug
	if s == nil {
		m.fail("no debug session; the debugger says which exceptions it can stop at once :debug-start starts one")
		return nil
	}
	if len(s.filters) == 0 {
		m.message = s.name + " cannot stop at exceptions"
		return nil
	}
	names := strings.Fields(arg)
	if len(names) == 0 {
		parts := make([]string, len(s.filters))
		for i, f := range s.filters {
			on := "off"
			if slices.Contains(s.exceptions, f.Filter) {
				on = "on"
			}
			parts[i] = fmt.Sprintf("%s (%s) %s", f.Filter, f.Label, on)
		}
		m.message = "exceptions: " + strings.Join(parts, ", ")
		return nil
	}
	var chosen []string
	for _, n := range names {
		switch {
		case n == "all":
			for _, f := range s.filters {
				chosen = append(chosen, f.Filter)
			}
		case n == "none":
		case slices.ContainsFunc(s.filters, func(f dap.ExceptionFilter) bool { return f.Filter == n }):
			chosen = append(chosen, n)
		default:
			known := make([]string, len(s.filters))
			for i, f := range s.filters {
				known[i] = f.Filter
			}
			m.fail(fmt.Sprintf("%s has no exception filter %q; it has %s, all and none", s.name, n, strings.Join(known, ", ")))
			return nil
		}
	}
	m.exceptionChoice = &chosen
	s.exceptions = activeFilters(s.filters, &chosen)
	if len(s.exceptions) == 0 {
		m.message = "the program stops at no exceptions"
	} else {
		m.message = "the program stops at exceptions: " + strings.Join(s.exceptions, ", ")
	}
	// Sent now, so a step given after it comes after it.
	ctx, cancel := context.WithTimeout(context.Background(), debugWait)
	wait := s.client.Send(ctx, "setExceptionBreakpoints", map[string]any{"filters": s.exceptions}, nil)
	return func() tea.Msg {
		defer cancel()
		return debugDone{"exceptions", wait()}
	}
}

// focusSourceWindow moves the focus off a terminal or pane before a stop
// shows source b: to a window showing b, else to one showing a file, so
// the program's terminal and output stay in sight.
func (m *Model) focusSourceWindow(b *buffer) {
	if m.b.term == nil && !m.b.panel {
		return
	}
	var other *window
	for _, w := range m.windows() {
		if w.b == b {
			m.focus(w)
			return
		}
		if other == nil && w.b.term == nil && !w.b.panel {
			other = w
		}
	}
	if other != nil {
		m.focus(other)
	}
}

// debugNote says something about the session in the message and in the
// [debug] pane, where it stays when later messages replace it; notes
// joined with "; " take a line each there.
func (m *Model) debugNote(s *debugSession, says string) {
	m.message = says
	out := &s.root().output
	for _, note := range strings.Split(says, "; ") {
		out.WriteString("[hang] " + note + "\n")
	}
	m.showPanel(config.Panel{Title: "debug", Text: out.String()})
}

// debugNoteDelay is how long hang waits before it says which breakpoints
// a session could not set as it started: js-debug answers the parent
// session's breakpoints as not set, and its child sets them; other
// adapters verify some later, once the code is loaded.
var debugNoteDelay = 1500 * time.Millisecond

// debugNotSetDue is the time to say which breakpoints a session could not
// set as it started, or, with at, that the adapter took one back.
type debugNotSetDue struct {
	s    *debugSession
	at   *breakpointAt
	says string
}

func notSetLater(s *debugSession) tea.Cmd {
	return tea.Tick(debugNoteDelay, func(time.Time) tea.Msg { return debugNotSetDue{s: s} })
}

// notSetShown says which breakpoints the session still could not set,
// unless a child session runs the program instead.
func (m *Model) notSetShown(msg debugNotSetDue) {
	s := msg.s
	if !m.ours(s) || len(s.children) > 0 {
		return
	}
	if at := msg.at; at != nil {
		if s.unverified[at.path][at.line] == msg.says {
			m.debugNote(s, msg.says)
		}
		return
	}
	var says []string
	for _, path := range slices.Sorted(maps.Keys(s.unverified)) {
		for _, line := range slices.Sorted(maps.Keys(s.unverified[path])) {
			says = append(says, s.unverified[path][line])
		}
	}
	if len(says) > 0 {
		m.debugNote(s, strings.Join(says, "; "))
	}
}

// debugHint says what to do about a debugger's failure to start, when
// hang knows: "; …" or "".
func debugHint(err error) string {
	if strings.Contains(err.Error(), "Version of Delve is too old") {
		return "; update it: go install github.com/go-delve/delve/cmd/dlv@latest"
	}
	return ""
}

// lldbFallback runs lldb-dap through xcrun on macOS, where Xcode and its
// command line tools have it without putting it on the PATH.
func lldbFallback() []string {
	if runtime.GOOS == "darwin" {
		return []string{"xcrun", "lldb-dap"}
	}
	return nil
}
