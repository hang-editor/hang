// Package daptest is a fake debug adapter for tests. A test binary that
// calls Main in its TestMain runs as the adapter when started with
// Config's command.
//
// Its program is a file whose lines run one after another: launch loads
// it (stopping on the first line with stopOnEntry), continue runs to the
// next line with a breakpoint or to the end, next goes one line on. A
// stop has the frame "main" on the current line and, past the first line,
// the caller "start" on the first. A frame's locals are its line number
// and the program, whose one child is its file name. Evaluating "line"
// gives the frame's line, "lines" three lines, "bad" an error and
// anything else "evaluated" and the expression. A breakpoint whose
// condition is "false" never stops; one with a log message prints it,
// {line} filled in, and goes on. Besides "main", the thread "worker"
// (2) waits in "work" on the last line. A line "raise" raises an
// exception, which stops the program when the filter "raised" is set.
// A line "goto K" jumps to line K twice, then goes on, so a loop hits a
// breakpoint three times; a hit condition "N" stops at the Nth hit only,
// ">= N" from the Nth on.
package daptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hang-editor/hang/internal/dap"
)

const envVar = "HANG_FAKE_DAP"

// Config returns an adapter config that runs the fake.
func Config() dap.Config {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return dap.Config{Name: "fake", Command: []string{exe, "-test.run=^$"}, Env: []string{envVar + "=1"}}
}

// TCPConfig returns a config that runs the fake listening on a port.
func TCPConfig() dap.Config {
	c := Config()
	c.PortArg = "--listen 127.0.0.1:{}"
	return c
}

// Main runs the fake adapter and exits when the environment asks for it;
// otherwise it returns at once.
func Main() {
	if os.Getenv(envVar) == "" {
		return
	}
	if i := slices.Index(os.Args, "--listen"); i >= 0 && i+1 < len(os.Args) {
		l, err := net.Listen("tcp", os.Args[i+1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		// Each connection is a session, as js-debug serves them; the
		// first one ending ends the adapter.
		conn, err := l.Accept()
		if err != nil {
			os.Exit(2)
		}
		go func() {
			for {
				child, err := l.Accept()
				if err != nil {
					return
				}
				go func() {
					serve(child, child)
					child.Close()
				}()
			}
		}()
		serve(conn, conn)
		os.Exit(0)
	}
	serve(os.Stdin, os.Stdout)
	os.Exit(0)
}

// serve is one session, until its connection ends or it disconnects.
func serve(in io.Reader, out io.Writer) {
	f := &fake{w: bufio.NewWriter(out), breakpoints: map[string][]dap.SourceBreakpoint{}}
	r := bufio.NewReader(in)
	for {
		m, err := dap.ReadMessage(r)
		if err != nil {
			return
		}
		if m.Type == "request" && !f.handle(m) {
			return
		}
		if m.Type == "response" && m.Command == "startDebugging" {
			out := "startDebugging: ok\n"
			if !m.Success {
				out = "startDebugging failed: " + m.Message + "\n"
			}
			f.event("output", dap.OutputEvent{Category: "console", Output: out})
		}
		if m.Type == "response" && m.Command == "runInTerminal" {
			var body struct {
				ProcessID int `json:"processId"`
			}
			_ = json.Unmarshal(m.Body, &body)
			out := fmt.Sprintf("running in a terminal as process %d\n", body.ProcessID)
			if !m.Success {
				out = "runInTerminal failed: " + m.Message + "\n"
			}
			f.event("output", dap.OutputEvent{Category: "console", Output: out})
		}
	}
}

type fake struct {
	w           *bufio.Writer
	seq         int
	program     string
	lines       int
	line        int // the current line, from 1; 0 before running
	breakpoints map[string][]dap.SourceBreakpoint
	stopOnEntry bool
	parentOnly  bool        // it asked for a child, which runs the program
	text        []string    // the program's lines
	exceptions  []string    // the exception filters set
	hits        map[int]int // how often each line's breakpoint was reached
	gotos       map[int]int // how often each goto line jumped
}

func (f *fake) send(m *dap.Message) {
	f.seq++
	m.Seq = f.seq
	_ = dap.WriteMessage(f.w, m)
	_ = f.w.Flush()
}

func (f *fake) reply(req *dap.Message, body any, err string) {
	m := &dap.Message{Type: "response", RequestSeq: req.Seq, Command: req.Command, Success: err == ""}
	m.Message = err
	if body != nil {
		m.Body, _ = json.Marshal(body)
	}
	f.send(m)
}

func (f *fake) event(name string, body any) {
	m := &dap.Message{Type: "event", Event: name}
	if body != nil {
		m.Body, _ = json.Marshal(body)
	}
	f.send(m)
}

// handle answers a request; false ends the adapter.
func (f *fake) handle(req *dap.Message) bool {
	var args map[string]any
	_ = json.Unmarshal(req.Arguments, &args)
	switch req.Command {
	case "initialize":
		f.reply(req, map[string]any{"supportsConfigurationDoneRequest": true, "supportsExceptionInfoRequest": true, "exceptionBreakpointFilters": []dap.ExceptionFilter{
			{Filter: "raised", Label: "Raised Exceptions"}, {Filter: "uncaught", Label: "Uncaught Exceptions", Default: true}}}, "")
		f.event("initialized", nil)
	case "launch":
		program, _ := args["program"].(string)
		data, err := os.ReadFile(program)
		if _, isTest := args["test"].(string); isTest && program == "" {
			data, err = nil, nil // a test runner, as zirric dap's, finds the program itself
		}
		if err != nil {
			f.reply(req, nil, "cannot read the program: "+err.Error())
			return true
		}
		f.program = program
		f.text = strings.Split(string(data), "\n")
		f.hits, f.gotos = map[int]int{}, map[int]int{}
		f.lines = strings.Count(string(data), "\n")
		f.stopOnEntry, _ = args["stopOnEntry"].(bool)
		f.reply(req, nil, "")
		if test, ok := args["test"].(string); ok {
			out := "testing " + test
			for _, k := range []string{"file", "cwd"} {
				if v, ok := args[k].(string); ok {
					out += " " + k + " " + v
				}
			}
			f.event("output", dap.OutputEvent{Category: "console", Output: out + "\n"})
		}
		// The program's arguments, folder and environment, as lldb-dap takes them.
		if argv, ok := args["args"].([]any); ok {
			f.event("output", dap.OutputEvent{Category: "console", Output: fmt.Sprintf("args %v cwd %v env %v\n", argv, args["cwd"], args["env"])})
		}
		// "child": ask the client for a child session running the same
		// program, as js-debug does for every program it runs.
		if child, _ := args["child"].(bool); child {
			f.parentOnly = true
			body, _ := json.Marshal(dap.StartDebuggingArgs{Request: "launch", Configuration: map[string]any{"program": program, "childOf": "fake"}})
			f.send(&dap.Message{Type: "request", Command: "startDebugging", Arguments: body})
		}
		// "terminal": the arguments to run in the client's terminal.
		if argv, ok := args["terminal"].([]any); ok {
			body, _ := json.Marshal(map[string]any{"kind": "integrated", "title": "fake program", "cwd": filepath.Dir(program),
				"args": argv, "env": map[string]any{"FAKE_DAP_VAR": "set by the adapter"}})
			f.send(&dap.Message{Type: "request", Command: "runInTerminal", Arguments: body})
		}
	case "setBreakpoints":
		var a struct {
			Source      dap.Source             `json:"source"`
			Breakpoints []dap.SourceBreakpoint `json:"breakpoints"`
		}
		_ = json.Unmarshal(req.Arguments, &a)
		// A breakpoint on an empty line is not set, as no code is there.
		var out []dap.Breakpoint
		for i, b := range a.Breakpoints {
			bp := dap.Breakpoint{ID: i + 1, Verified: true, Line: b.Line}
			if f.parentOnly { // as js-debug's: its child sets them
				bp.Verified, bp.Message = false, "Unbound breakpoint"
			}
			if b.Line-1 < len(f.text) && strings.TrimSpace(f.text[b.Line-1]) == "" {
				bp.Verified, bp.Message = false, "no code on this line"
			}
			// One on a comment moves to the next line, as debugpy's do.
			if b.Line-1 < len(f.text) && strings.HasPrefix(f.text[b.Line-1], "#") {
				bp.Line = b.Line + 1
			}
			out = append(out, bp)
		}
		f.breakpoints[a.Source.Path] = a.Breakpoints
		f.reply(req, map[string]any{"breakpoints": out}, "")
	case "exceptionInfo":
		f.reply(req, dap.ExceptionInfo{ExceptionID: "RuntimeError", Description: fmt.Sprintf("raised on line %d", f.line)}, "")
	case "setExceptionBreakpoints":
		var a struct {
			Filters []string `json:"filters"`
		}
		_ = json.Unmarshal(req.Arguments, &a)
		f.exceptions = a.Filters
		f.reply(req, nil, "")
	case "configurationDone":
		f.reply(req, nil, "")
		if f.parentOnly {
			break // as js-debug's parent session, it runs nothing itself
		}
		f.event("output", dap.OutputEvent{Category: "stdout", Output: "running " + f.program + "\n"})
		if f.stopOnEntry {
			f.stop(1, "entry")
		} else {
			f.run(1)
		}
	case "threads":
		f.reply(req, map[string]any{"threads": []dap.Thread{{ID: 1, Name: "main"}, {ID: 2, Name: "worker"}}}, "")
	case "stackTrace":
		frames := f.frames()
		if id, _ := args["threadId"].(float64); id == 2 && f.line > 0 {
			// The worker waits on the last line.
			frames = []dap.StackFrame{{ID: 2, Name: "work", Source: &dap.Source{Path: f.program}, Line: f.lines, Column: 1}}
		}
		f.reply(req, map[string]any{"stackFrames": frames, "totalFrames": len(frames)}, "")
	case "scopes":
		id, _ := args["frameId"].(float64)
		f.reply(req, map[string]any{"scopes": []dap.Scope{{Name: "Locals", VariablesReference: (int(id) + 1) * 10}}}, "")
	case "variables":
		ref, _ := args["variablesReference"].(float64)
		vars := []dap.Variable{}
		if ref == 1000 {
			vars = append(vars, dap.Variable{Name: "name", Value: fmt.Sprintf("%q", filepath.Base(f.program)), Type: "string"})
		} else {
			for _, fr := range f.frames() {
				if (fr.ID+1)*10 == int(ref) {
					vars = append(vars, dap.Variable{Name: "line", Value: fmt.Sprint(fr.Line), Type: "int"},
						dap.Variable{Name: "program", Value: "{...}", Type: "Program", VariablesReference: 1000})
				}
			}
		}
		f.reply(req, map[string]any{"variables": vars}, "")
	case "evaluate":
		expr, _ := args["expression"].(string)
		id, inFrame := args["frameId"].(float64)
		result := "evaluated " + expr
		switch expr {
		case "line": // the line of the frame asked about
			result = "no frame was given"
			for _, fr := range f.frames() {
				if !inFrame {
					break
				}
				if fr.ID == int(id) {
					result = fmt.Sprint(fr.Line)
				}
			}
		case "lines":
			result = strings.Repeat("a line\n", 3)
		case "bad":
			f.reply(req, nil, "cannot evaluate bad")
			return true
		case "crash": // the adapter dies
			fmt.Fprintln(os.Stderr, "fake adapter: segmentation fault")
			os.Exit(4)
		}
		f.reply(req, map[string]any{"result": result, "variablesReference": 0}, "")
	case "continue":
		f.reply(req, map[string]any{"allThreadsContinued": true}, "")
		f.run(f.line + 1)
	case "next", "stepIn", "stepOut":
		f.reply(req, nil, "")
		if f.line+1 > f.lines {
			f.finish()
		} else {
			f.stop(f.line+1, "step")
		}
	case "pause":
		f.reply(req, nil, "")
		f.stop(max(f.line, 1), "pause")
	case "disconnect":
		f.reply(req, nil, "")
		return false
	default:
		f.reply(req, nil, "the fake does not know "+req.Command)
	}
	return true
}

// run goes on from line to the next breakpoint, or to the end.
// frames are the stack where the program is.
func (f *fake) frames() []dap.StackFrame {
	frames := []dap.StackFrame{}
	if f.line > 0 {
		frames = append(frames, dap.StackFrame{ID: 0, Name: "main", Source: &dap.Source{Path: f.program}, Line: f.line, Column: 1})
	}
	if f.line > 1 {
		frames = append(frames, dap.StackFrame{ID: 1, Name: "start", Source: &dap.Source{Path: f.program}, Line: 1, Column: 1})
	}
	return frames
}

func (f *fake) run(from int) {
	for l := from; l <= f.lines; l++ {
		if strings.TrimSpace(f.text[l-1]) == "raise" && slices.Contains(f.exceptions, "raised") {
			f.stop(l, "exception")
			return
		}
		i := slices.IndexFunc(f.breakpoints[f.program], func(b dap.SourceBreakpoint) bool { return b.Line == l })
		if i >= 0 {
			f.hits[l]++
			if f.breakAt(f.breakpoints[f.program][i], l) {
				return
			}
		}
		// "goto K" jumps to line K, twice, then goes on.
		var to int
		if _, err := fmt.Sscanf(strings.TrimSpace(f.text[l-1]), "goto %d", &to); err == nil && f.gotos[l] < 2 {
			f.gotos[l]++
			l = to - 1
		}
	}
	f.finish()
}

// breakAt handles reaching a breakpoint; it reports whether the program
// stopped.
func (f *fake) breakAt(b dap.SourceBreakpoint, l int) bool {
	if h := strings.TrimSpace(b.HitCondition); h != "" {
		var n int
		switch {
		case strings.HasPrefix(h, ">="):
			fmt.Sscanf(strings.TrimSpace(h[2:]), "%d", &n)
			if f.hits[l] < n {
				return false
			}
		default:
			fmt.Sscanf(h, "%d", &n)
			if f.hits[l] != n {
				return false
			}
		}
	}
	switch {
	case b.Condition == "false":
	case b.LogMessage != "":
		msg := strings.ReplaceAll(b.LogMessage, "{line}", fmt.Sprint(l))
		f.event("output", dap.OutputEvent{Category: "console", Output: msg + "\n"})
	default:
		f.stop(l, "breakpoint")
		return true
	}
	return false
}

func (f *fake) stop(line int, reason string) {
	f.line = line
	f.event("stopped", dap.StoppedEvent{Reason: reason, ThreadID: 1})
}

func (f *fake) finish() {
	f.line = 0
	f.event("exited", dap.ExitedEvent{ExitCode: 0})
	f.event("terminated", nil)
}
