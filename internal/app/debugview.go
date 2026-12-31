package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/dap"
	"github.com/hang-editor/hang/internal/ui/picker"
)

// frameItem is a stack frame in the :debug-frames picker.
type frameItem struct {
	s *debugSession
	f dap.StackFrame
}

// variableNode is a scope or variable in the :debug-variables tree; one
// with a reference has children, fetched when opened.
type variableNode struct {
	s    *debugSession
	ref  int
	stop int // references hold only for the stop they came from
}

type (
	debugFrames struct {
		s      *debugSession
		stop   int
		frames []dap.StackFrame
		err    error
	}
	debugVariables struct {
		s    *debugSession
		stop int
		// parent is the node opened, or nil for the frame's scopes.
		parent *variableNode
		items  []picker.Item
		err    error
	}
)

// stoppedSession is the session when the program is stopped, or nil with
// a message saying why not.
func (m *Model) stoppedSession(command string) *debugSession {
	switch s := m.debug; {
	case s == nil:
		m.fail("no debug session; :debug-start starts one")
	case !s.stopped:
		m.fail(":" + command + " needs the program stopped; :debug-pause stops it")
	default:
		return s
	}
	return nil
}

// debugFramesPicker is :debug-frames: the stack where the program
// stopped, innermost first; choosing a frame shows it and makes it the
// frame of :debug-variables.
func (m *Model) debugFramesPicker() tea.Cmd {
	s := m.stoppedSession("debug-frames")
	if s == nil {
		return nil
	}
	thread, stop := s.thread, s.stops
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		frames, err := s.client.StackTrace(ctx, thread)
		return debugFrames{s, stop, frames, err}
	}
}

func (m *Model) debugFramesShown(msg debugFrames) {
	switch {
	case msg.s != m.debug:
	case !msg.s.still(msg.stop):
		m.wentOn()
	case msg.err != nil:
		m.fail("debug: " + oneLine(msg.err.Error()))
	case len(msg.frames) == 0:
		m.message = "the stack is empty"
	default:
		items := make([]picker.Item, len(msg.frames))
		displayPath := displayPaths()
		for i, f := range msg.frames {
			where := "no source"
			if f.Source != nil && f.Source.Path != "" {
				where = fmt.Sprintf("%s:%d", displayPath(f.Source.Path), f.Line)
			}
			label := fmt.Sprintf("%s  %s", f.Name, where)
			if f.ID == msg.s.frame {
				label = "▶ " + label
			}
			items[i] = picker.Item{Label: label, Value: frameItem{msg.s, f}}
		}
		m.picker, m.pickerKind = picker.New("Stack frames"), "debug_frames"
		m.picker.Ordered = true
		m.picker.SetItems(items)
	}
}

// chooseFrame shows a frame and makes it the one :debug-variables and
// the watches use.
func (m *Model) chooseFrame(v frameItem) tea.Cmd {
	if v.s != m.debug {
		m.fail("that debug session ended")
		return nil
	}
	v.s.frame = v.f.ID
	if v.f.Source == nil || v.f.Source.Path == "" {
		m.message = v.f.Name + " has no source file"
		return m.evalWatches(v.s)
	}
	b, err := m.openFile(v.f.Source.Path)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	m.focusSourceWindow(b)
	m.b.ed.PushJump()
	m.show(b)
	goToLine(b, v.f.Line, v.f.Column)
	m.scroll()
	m.message = fmt.Sprintf("frame %s at line %d", v.f.Name, v.f.Line)
	return m.evalWatches(v.s)
}

// debugVariablesPicker is :debug-variables: the scopes of the chosen
// frame (where the program stopped, unless :debug-frames chose another)
// and their variables, as a tree whose structured values open.
func (m *Model) debugVariablesPicker() tea.Cmd {
	s := m.stoppedSession("debug-variables")
	if s == nil {
		return nil
	}
	frame, stop := s.frame, s.stops
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		scopes, err := s.client.Scopes(ctx, frame)
		if err != nil {
			return debugVariables{s: s, stop: stop, err: err}
		}
		var items []picker.Item
		for _, sc := range scopes {
			node := &variableNode{s, sc.VariablesReference, stop}
			if sc.Expensive || sc.VariablesReference == 0 {
				// Fetched when opened only: globals can be many.
				items = append(items, picker.Item{Label: sc.Name, Value: node, Lazy: sc.VariablesReference > 0})
				continue
			}
			items = append(items, picker.Item{Label: sc.Name, Value: node})
			vars, err := s.client.Variables(ctx, sc.VariablesReference)
			if err != nil {
				return debugVariables{s: s, stop: stop, err: err}
			}
			for _, it := range variableItems(s, vars, stop) {
				it.Depth = 1
				items = append(items, it)
			}
		}
		return debugVariables{s: s, stop: stop, items: items}
	}
}

// variableItems are variables as tree items: "name: type = value".
func variableItems(s *debugSession, vars []dap.Variable, stop int) []picker.Item {
	items := make([]picker.Item, len(vars))
	for i, v := range vars {
		label := v.Name
		if v.Type != "" {
			label += ": " + v.Type
		}
		if v.Value != "" {
			label += " = " + oneLine(v.Value)
		}
		items[i] = picker.Item{Label: label, Value: &variableNode{s, v.VariablesReference, stop}, Lazy: v.VariablesReference > 0}
	}
	return items
}

// expandVariable fetches the children of an opened variable.
func expandVariable(n *variableNode) tea.Cmd {
	if !n.s.still(n.stop) {
		return func() tea.Msg { return debugVariables{s: n.s, stop: n.stop, parent: n} }
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		vars, err := n.s.client.Variables(ctx, n.ref)
		return debugVariables{s: n.s, stop: n.stop, parent: n, items: variableItems(n.s, vars, n.stop), err: err}
	}
}

func (m *Model) debugVariablesShown(msg debugVariables) {
	if msg.s != m.debug {
		return
	}
	if !msg.s.still(msg.stop) {
		m.wentOn()
		return
	}
	if msg.err != nil {
		m.fail("debug: " + oneLine(msg.err.Error()))
		return
	}
	if msg.parent != nil {
		if m.picker != nil && m.pickerKind == "debug_variables" {
			m.picker.AddChildren(msg.parent, msg.items)
		}
		return
	}
	if len(msg.items) == 0 {
		m.message = "no variables here"
		return
	}
	m.picker, m.pickerKind = picker.New("Variables"), "debug_variables"
	m.picker.Ordered, m.picker.Tree, m.picker.OpenTop = true, true, true
	m.picker.SetItems(msg.items)
}

type debugEvaluated struct {
	s            *debugSession
	expr, result string
	err          error
}

// debugEval is :debug-eval: the expression, or the primary selection
// when none is given, evaluated by the debugger in the chosen frame.
func (m *Model) debugEval(expr string) tea.Cmd {
	s := m.stoppedSession("debug-eval")
	if s == nil {
		return nil
	}
	if strings.TrimSpace(expr) == "" {
		r := m.b.ed.Selection().PrimaryRange()
		expr = m.b.ed.Text().Slice(r.From(), r.To())
	}
	expr = strings.TrimSpace(expr)
	if expr == "" {
		m.fail(":debug-eval needs an expression; name one or select it")
		return nil
	}
	frame := s.frame
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		result, err := s.client.Evaluate(ctx, expr, frame)
		return debugEvaluated{s, expr, result, err}
	}
}

// debugEvaluatedShown shows a result: in the message when it is one
// line, else in the [debug eval] pane.
func (m *Model) debugEvaluatedShown(msg debugEvaluated) {
	switch {
	case msg.s != m.debug:
	case msg.err != nil:
		m.fail(oneLine(msg.expr) + ": " + oneLine(msg.err.Error()))
	case strings.Contains(strings.TrimSpace(msg.result), "\n"):
		m.showPanel(config.Panel{Title: "debug eval", Text: msg.expr + "\n=\n" + msg.result})
	default:
		m.message = oneLine(msg.expr) + " = " + msg.result
	}
}

// threadItem is a thread in the :debug-threads picker.
type threadItem struct {
	s      *debugSession
	thread dap.Thread
}

type (
	debugThreads struct {
		s       *debugSession
		stop    int
		threads []dap.Thread
		err     error
	}
	debugThreadChosen struct {
		s      *debugSession
		thread dap.Thread
		frames []dap.StackFrame
		err    error
	}
)

// debugThreadsPicker is :debug-threads: the program's threads; choosing
// one shows where it is, and makes it the thread that :debug-frames,
// the steps and continue act on.
func (m *Model) debugThreadsPicker() tea.Cmd {
	s := m.stoppedSession("debug-threads")
	if s == nil {
		return nil
	}
	stop := s.stops
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		threads, err := s.client.Threads(ctx)
		return debugThreads{s, stop, threads, err}
	}
}

func (m *Model) debugThreadsShown(msg debugThreads) {
	switch {
	case msg.s != m.debug:
	case !msg.s.still(msg.stop):
		m.wentOn()
	case msg.err != nil:
		m.fail("debug: " + oneLine(msg.err.Error()))
	case len(msg.threads) == 0:
		m.message = "the program has no threads"
	default:
		items := make([]picker.Item, len(msg.threads))
		for i, t := range msg.threads {
			label := fmt.Sprintf("%s  (%d)", t.Name, t.ID)
			if t.ID == msg.s.thread {
				label = "▶ " + label
			}
			items[i] = picker.Item{Label: label, Value: threadItem{msg.s, t}}
		}
		m.picker, m.pickerKind = picker.New("Threads"), "debug_threads"
		m.picker.Ordered = true
		m.picker.SetItems(items)
	}
}

// chooseThread makes a thread the current one and asks where it is.
func (m *Model) chooseThread(v threadItem) tea.Cmd {
	if v.s != m.debug {
		m.fail("that debug session ended")
		return nil
	}
	v.s.thread = v.thread.ID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		frames, err := v.s.client.StackTrace(ctx, v.thread.ID)
		return debugThreadChosen{v.s, v.thread, frames, err}
	}
}

func (m *Model) debugThreadChosenShown(msg debugThreadChosen) tea.Cmd {
	var cmd tea.Cmd
	switch {
	case msg.s != m.debug:
	case msg.err != nil:
		m.fail("debug: " + oneLine(msg.err.Error()))
	case len(msg.frames) == 0:
		m.message = "thread " + msg.thread.Name + " has no frames"
	default:
		f := msg.frames[0]
		cmd = m.chooseFrame(frameItem{msg.s, f})
		if !m.isError && f.Source != nil && f.Source.Path != "" {
			m.message = fmt.Sprintf("thread %s, in %s at line %d", msg.thread.Name, f.Name, f.Line)
		}
	}
	return cmd
}

type debugWatched struct {
	s     *debugSession
	stop  int // the stop they were evaluated at
	lines []string
}

// evalWatches evaluates the watched expressions in the chosen frame, for
// the [watches] pane.
func (m *Model) evalWatches(s *debugSession) tea.Cmd {
	if len(m.watches) == 0 || s == nil || !s.stopped {
		return nil
	}
	exprs, frame, stop := slices.Clone(m.watches), s.frame, s.stops
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		lines := make([]string, len(exprs))
		for i, e := range exprs {
			v, err := s.client.Evaluate(ctx, e, frame)
			if err != nil {
				v = "(" + oneLine(err.Error()) + ")"
			}
			lines[i] = e + " = " + oneLine(v)
		}
		return debugWatched{s, stop, lines}
	}
}

func (m *Model) debugWatchedShown(msg debugWatched) {
	// Values from a stop the program has left would be stale, or errors
	// about a thread that runs again.
	if msg.s == m.debug && msg.s.still(msg.stop) {
		m.showPanel(config.Panel{Title: "watches", Text: strings.Join(msg.lines, "\n") + "\n"})
	}
}

// debugWatch is :debug-watch: it adds an expression to evaluate at every
// stop, and evaluates the watches now if the program is stopped.
func (m *Model) debugWatch(expr string) tea.Cmd {
	expr = strings.TrimSpace(expr)
	if expr != "" && !slices.Contains(m.watches, expr) {
		m.watches = append(m.watches, expr)
	}
	if len(m.watches) == 0 {
		m.fail(":debug-watch needs an expression to watch")
		return nil
	}
	m.message = "watching " + strings.Join(m.watches, ", ")
	return m.evalWatches(m.debug)
}

// debugUnwatch is :debug-unwatch: it stops watching an expression, or
// all of them.
func (m *Model) debugUnwatch(expr string) tea.Cmd {
	expr = strings.TrimSpace(expr)
	switch {
	case expr == "":
		m.watches = nil
		m.message = "watching nothing"
		return nil
	case !slices.Contains(m.watches, expr):
		m.fail("not watching " + expr)
		return nil
	}
	m.watches = slices.DeleteFunc(m.watches, func(w string) bool { return w == expr })
	m.message = "stopped watching " + expr
	return m.evalWatches(m.debug)
}

// breakpointItem is a breakpoint in the :debug-breakpoints picker.
type breakpointItem struct {
	b    *buffer
	line int // from 0
}

// debugBreakpointsPicker is :debug-breakpoints: the breakpoints of the
// open files, each with its line's text and what it waits for.
func (m *Model) debugBreakpointsPicker() {
	var items []picker.Item
	for _, b := range m.bufs {
		if b.path == "" || !b.ed.HasBreakpoints() {
			continue
		}
		t := b.ed.Text()
		displayPath := displayPaths()
		for _, bp := range b.ed.BreakpointList() {
			text := strings.TrimSpace(strings.TrimRight(t.Slice(t.LineStart(bp.Line), t.LineEnd(bp.Line)), "\r\n"))
			label := fmt.Sprintf("%s:%d  %s", displayPath(b.path), bp.Line+1, text)
			if !bp.Plain() {
				label += "  (" + strings.TrimPrefix(breakpointSays(bp), "the breakpoint ") + ")"
			}
			items = append(items, picker.Item{Label: label, Value: breakpointItem{b, bp.Line}})
		}
	}
	if len(items) == 0 {
		m.message = "no breakpoints in the open files; space G b sets one"
		return
	}
	m.picker, m.pickerKind = picker.New("Breakpoints"), "debug_breakpoints"
	m.picker.Ordered = true
	m.picker.SetItems(items)
}

func (m *Model) goToBreakpoint(v breakpointItem) {
	if !slices.Contains(m.bufs, v.b) {
		m.fail("that file was closed")
		return
	}
	m.b.ed.PushJump()
	m.show(v.b)
	goToLine(v.b, v.line+1, 1)
	m.scroll()
}

// still reports whether the program is stopped at the stop counted stop:
// answers about an earlier one, such as variable references, no longer
// hold.
func (s *debugSession) still(stop int) bool { return s.stopped && s.stops == stop }

// wentOn says an answer came after the program left the stop it was
// about.
func (m *Model) wentOn() {
	m.message = "the program went on before the debugger answered; ask again when it stops"
}
