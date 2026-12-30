package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/config"
	"code.knabel.dev/zirric-lang/hang/internal/dap"
)

// Debugger is a debug adapter and how to launch a program with it.
type Debugger struct {
	dap.Config
	// Files are the extensions of the files it debugs, as ".py".
	Files []string
	// Launch are the launch request's arguments; in strings, {file} is
	// the program's absolute path and {dir} its folder.
	Launch map[string]any
}

// debugWait is how long a debug request may take.
const debugWait = 10 * time.Second

// debugSession is a running debug session.
type debugSession struct {
	client *dap.Client
	name   string
	// thread is the thread that stopped last; stopped tells whether the
	// program is stopped, at stopPath and stopLine (from 0).
	thread   int
	stopped  bool
	stopPath string
	stopLine int
	output   strings.Builder
	// sent are the breakpoint lines the adapter has, by file.
	sent map[string][]int
}

type (
	debugStarted struct {
		s     *debugSession
		early []dap.Event
		err   error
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
	}
	debugDone struct {
		what string
		err  error
	}
)

// debuggerFor is the debugger of a file, by its extension.
func (m *Model) debuggerFor(path string) (Debugger, bool) {
	ext := filepath.Ext(path)
	for _, d := range m.opts.Debuggers {
		if slices.Contains(d.Files, ext) {
			return d, true
		}
	}
	return Debugger{}, false
}

// fillLaunch puts the program's path into a launch template.
func fillLaunch(v any, file string) any {
	switch v := v.(type) {
	case string:
		return strings.NewReplacer("{file}", file, "{dir}", filepath.Dir(file)).Replace(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = fillLaunch(e, file)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = fillLaunch(e, file)
		}
		return out
	}
	return v
}

// breakpointsByFile are the breakpoints of the open files, lines from 0.
func (m *Model) breakpointsByFile() map[string][]int {
	out := map[string][]int{}
	for _, b := range m.bufs {
		if b.path == "" {
			continue
		}
		if abs, err := filepath.Abs(b.path); err == nil && b.ed.HasBreakpoints() {
			out[abs] = b.ed.Breakpoints()
		}
	}
	return out
}

func sourceBreakpoints(lines []int) []dap.SourceBreakpoint {
	out := make([]dap.SourceBreakpoint, len(lines))
	for i, l := range lines {
		out[i] = dap.SourceBreakpoint{Line: l + 1}
	}
	return out
}

// debugStart is :debug-start: it launches the program (the shown file
// unless named) with the debugger of its kind, the breakpoints set.
func (m *Model) debugStart(arg string) tea.Cmd {
	if m.debug != nil {
		m.fail("a debug session is running; :debug-stop ends it")
		return nil
	}
	program := arg
	if program == "" {
		program = m.b.path
	}
	if program == "" {
		m.fail(":debug-start needs a program; name one or open its file")
		return nil
	}
	abs, err := filepath.Abs(program)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	d, ok := m.debuggerFor(abs)
	if !ok {
		m.fail("no debugger for " + filepath.Base(abs) + " files; add one in the config")
		return nil
	}
	args, _ := fillLaunch(d.Launch, abs).(map[string]any)
	bps := m.breakpointsByFile()
	m.message = "starting " + d.Name + "…"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		c, err := dap.Start(d.Config)
		if err != nil {
			return debugStarted{err: err}
		}
		s := &debugSession{client: c, name: d.Name, stopLine: -1, sent: map[string][]int{}}
		fail := func(err error) tea.Msg {
			c.Close()
			return debugStarted{err: err}
		}
		if err := c.Initialize(ctx); err != nil {
			return fail(err)
		}
		// Launch, and set the breakpoints once the adapter is initialized:
		// some adapters answer launch only after configurationDone.
		waitLaunch := c.Launch(ctx, args) // sent before the breakpoints
		launched := make(chan error, 1)
		go func() { launched <- waitLaunch() }()
		var early []dap.Event
		launchDone := false
	wait:
		for {
			select {
			case ev, ok := <-c.Events():
				if !ok {
					return fail(fmt.Errorf("debug adapter %s exited", d.Name))
				}
				if ev.Name == "initialized" {
					break wait
				}
				early = append(early, ev)
			case err := <-launched:
				if err != nil {
					return fail(err)
				}
				launchDone = true
			case <-ctx.Done():
				return fail(fmt.Errorf("debug adapter %s did not get ready", d.Name))
			}
		}
		for path, lines := range bps {
			if _, err := c.SetBreakpoints(ctx, path, sourceBreakpoints(lines)); err != nil {
				return fail(err)
			}
			s.sent[path] = lines
		}
		if err := c.ConfigurationDone(ctx); err != nil {
			return fail(err)
		}
		if !launchDone {
			if err := <-launched; err != nil {
				return fail(err)
			}
		}
		return debugStarted{s: s, early: early}
	}
}

// debugListen waits for the session's next event.
func debugListen(s *debugSession) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-s.client.Events()
		return debugEvent{s, ev, ok}
	}
}

func (m *Model) debugStarted(msg debugStarted) tea.Cmd {
	if msg.err != nil {
		m.fail("debug: " + oneLine(msg.err.Error()))
		return nil
	}
	m.debug = msg.s
	m.message = "debugging with " + msg.s.name
	var cmds []tea.Cmd
	for _, ev := range msg.early {
		cmds = append(cmds, m.debugEventCmd(msg.s, ev))
	}
	return tea.Batch(append(cmds, debugListen(msg.s))...)
}

func (m *Model) debugEvent(msg debugEvent) tea.Cmd {
	if msg.s != m.debug {
		return nil // a session that ended
	}
	if !msg.ok {
		m.endDebug("the debug adapter exited")
		return nil
	}
	cmd := m.debugEventCmd(msg.s, msg.ev)
	if m.debug == nil {
		return cmd
	}
	return tea.Batch(cmd, debugListen(msg.s))
}

// debugEventCmd handles an event of the adapter.
func (m *Model) debugEventCmd(s *debugSession, ev dap.Event) tea.Cmd {
	switch ev.Name {
	case "stopped":
		var body dap.StoppedEvent
		_ = json.Unmarshal(ev.Body, &body)
		if body.ThreadID != 0 {
			s.thread = body.ThreadID
		}
		s.stopped = true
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
			return debugStopped{s: s, reason: reason, frame: &frames[0]}
		}
	case "continued":
		s.stopped, s.stopLine = false, -1
	case "output":
		var body dap.OutputEvent
		_ = json.Unmarshal(ev.Body, &body)
		if body.Category == "telemetry" {
			return nil
		}
		s.output.WriteString(body.Output)
		m.showPanel(config.Panel{Title: "debug", Text: s.output.String()})
	case "exited":
		var body dap.ExitedEvent
		_ = json.Unmarshal(ev.Body, &body)
		m.message = fmt.Sprintf("the program exited with code %d", body.ExitCode)
	case "terminated":
		msg := m.message
		m.endDebug("")
		if msg == "" || !strings.HasPrefix(msg, "the program exited") {
			msg = "the debug session ended"
		}
		m.message = msg
	}
	return nil
}

func (m *Model) debugStopped(msg debugStopped) {
	s := msg.s
	if s != m.debug {
		return
	}
	if msg.err != nil || msg.frame == nil {
		m.message = "stopped (" + msg.reason + "), but where is unknown"
		if msg.err != nil {
			m.message += ": " + oneLine(msg.err.Error())
		}
		return
	}
	f := msg.frame
	if f.Source == nil || f.Source.Path == "" {
		m.message = fmt.Sprintf("stopped (%s) in %s, which has no source file", msg.reason, f.Name)
		return
	}
	b, err := m.openFile(f.Source.Path)
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.show(b)
	goToLine(b, f.Line, f.Column)
	m.scroll()
	s.stopPath, s.stopLine = f.Source.Path, f.Line-1
	m.message = fmt.Sprintf("stopped (%s) in %s at line %d", msg.reason, f.Name, f.Line)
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
	if m.debug == nil {
		m.fail("no debug session")
		return
	}
	m.endDebug("the debug session ended")
}

// endDebug forgets the session and stops its adapter in the background.
func (m *Model) endDebug(message string) {
	s := m.debug
	m.debug = nil
	if message != "" {
		m.message = message
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.client.Disconnect(ctx)
		s.client.Close()
	}()
}

// syncBreakpoints sends the adapter the breakpoints changed since the last
// time, after every update of a session.
func (m *Model) syncBreakpoints() tea.Cmd {
	s := m.debug
	if s == nil {
		return nil
	}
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
		wait := s.client.Send(ctx, "setBreakpoints", map[string]any{"source": dap.Source{Path: path}, "breakpoints": sourceBreakpoints(lines)}, nil)
		cmds = append(cmds, func() tea.Msg {
			defer cancel()
			return debugDone{"breakpoints", wait()}
		})
	}
	return tea.Batch(cmds...)
}
