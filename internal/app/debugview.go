package app

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/config"
	"code.knabel.dev/zirric-lang/hang/internal/dap"
	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
)

// frameItem is a stack frame in the :debug-frames picker.
type frameItem struct {
	s *debugSession
	f dap.StackFrame
}

// variableNode is a scope or variable in the :debug-variables tree; one
// with a reference has children, fetched when opened.
type variableNode struct {
	s   *debugSession
	ref int
}

type (
	debugFrames struct {
		s      *debugSession
		frames []dap.StackFrame
		err    error
	}
	debugVariables struct {
		s *debugSession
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
	thread := s.thread
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		frames, err := s.client.StackTrace(ctx, thread)
		return debugFrames{s, frames, err}
	}
}

func (m *Model) debugFramesShown(msg debugFrames) {
	switch {
	case msg.s != m.debug:
	case msg.err != nil:
		m.fail("debug: " + oneLine(msg.err.Error()))
	case len(msg.frames) == 0:
		m.message = "the stack is empty"
	default:
		items := make([]picker.Item, len(msg.frames))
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

// chooseFrame shows a frame and makes it the one :debug-variables shows.
func (m *Model) chooseFrame(v frameItem) {
	if v.s != m.debug {
		m.fail("that debug session ended")
		return
	}
	v.s.frame = v.f.ID
	if v.f.Source == nil || v.f.Source.Path == "" {
		m.message = v.f.Name + " has no source file"
		return
	}
	b, err := m.openFile(v.f.Source.Path)
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.b.ed.PushJump()
	m.show(b)
	goToLine(b, v.f.Line, v.f.Column)
	m.scroll()
	m.message = fmt.Sprintf("frame %s at line %d", v.f.Name, v.f.Line)
}

// debugVariablesPicker is :debug-variables: the scopes of the chosen
// frame (where the program stopped, unless :debug-frames chose another)
// and their variables, as a tree whose structured values open.
func (m *Model) debugVariablesPicker() tea.Cmd {
	s := m.stoppedSession("debug-variables")
	if s == nil {
		return nil
	}
	frame := s.frame
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		scopes, err := s.client.Scopes(ctx, frame)
		if err != nil {
			return debugVariables{s: s, err: err}
		}
		var items []picker.Item
		for _, sc := range scopes {
			node := &variableNode{s, sc.VariablesReference}
			if sc.Expensive || sc.VariablesReference == 0 {
				// Fetched when opened only: globals can be many.
				items = append(items, picker.Item{Label: sc.Name, Value: node, Lazy: sc.VariablesReference > 0})
				continue
			}
			items = append(items, picker.Item{Label: sc.Name, Value: node})
			vars, err := s.client.Variables(ctx, sc.VariablesReference)
			if err != nil {
				return debugVariables{s: s, err: err}
			}
			for _, it := range variableItems(s, vars) {
				it.Depth = 1
				items = append(items, it)
			}
		}
		return debugVariables{s: s, items: items}
	}
}

// variableItems are variables as tree items: "name: type = value".
func variableItems(s *debugSession, vars []dap.Variable) []picker.Item {
	items := make([]picker.Item, len(vars))
	for i, v := range vars {
		label := v.Name
		if v.Type != "" {
			label += ": " + v.Type
		}
		if v.Value != "" {
			label += " = " + oneLine(v.Value)
		}
		items[i] = picker.Item{Label: label, Value: &variableNode{s, v.VariablesReference}, Lazy: v.VariablesReference > 0}
	}
	return items
}

// expandVariable fetches the children of an opened variable.
func expandVariable(n *variableNode) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		vars, err := n.s.client.Variables(ctx, n.ref)
		return debugVariables{s: n.s, parent: n, items: variableItems(n.s, vars), err: err}
	}
}

func (m *Model) debugVariablesShown(msg debugVariables) {
	if msg.s != m.debug {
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
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		threads, err := s.client.Threads(ctx)
		return debugThreads{s, threads, err}
	}
}

func (m *Model) debugThreadsShown(msg debugThreads) {
	switch {
	case msg.s != m.debug:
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

func (m *Model) debugThreadChosenShown(msg debugThreadChosen) {
	switch {
	case msg.s != m.debug:
	case msg.err != nil:
		m.fail("debug: " + oneLine(msg.err.Error()))
	case len(msg.frames) == 0:
		m.message = "thread " + msg.thread.Name + " has no frames"
	default:
		f := msg.frames[0]
		m.chooseFrame(frameItem{msg.s, f})
		if !m.isError && f.Source != nil && f.Source.Path != "" {
			m.message = fmt.Sprintf("thread %s, in %s at line %d", msg.thread.Name, f.Name, f.Line)
		}
	}
}
