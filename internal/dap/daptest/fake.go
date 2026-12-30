// Package daptest is a fake debug adapter for tests. A test binary that
// calls Main in its TestMain runs as the adapter when started with
// Config's command.
//
// Its program is a file whose lines run one after another: launch loads
// it (stopping on the first line with stopOnEntry), continue runs to the
// next line with a breakpoint or to the end, next goes one line on. Each
// stop has one frame, on the current line, whose only variable is that
// line's number.
package daptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strings"

	"code.knabel.dev/zirric-lang/hang/internal/dap"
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
	var in io.Reader = os.Stdin
	var out io.Writer = os.Stdout
	if i := slices.Index(os.Args, "--listen"); i >= 0 && i+1 < len(os.Args) {
		l, err := net.Listen("tcp", os.Args[i+1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		conn, err := l.Accept()
		if err != nil {
			os.Exit(2)
		}
		in, out = conn, conn
	}
	f := &fake{w: bufio.NewWriter(out), breakpoints: map[string][]int{}}
	r := bufio.NewReader(in)
	for {
		m, err := dap.ReadMessage(r)
		if err != nil {
			os.Exit(0)
		}
		if m.Type == "request" && !f.handle(m) {
			os.Exit(0)
		}
	}
}

type fake struct {
	w           *bufio.Writer
	seq         int
	program     string
	lines       int
	line        int // the current line, from 1; 0 before running
	breakpoints map[string][]int
	stopOnEntry bool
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
		f.reply(req, map[string]any{"supportsConfigurationDoneRequest": true}, "")
		f.event("initialized", nil)
	case "launch":
		program, _ := args["program"].(string)
		data, err := os.ReadFile(program)
		if err != nil {
			f.reply(req, nil, "cannot read the program: "+err.Error())
			return true
		}
		f.program = program
		f.lines = strings.Count(string(data), "\n")
		f.stopOnEntry, _ = args["stopOnEntry"].(bool)
		f.reply(req, nil, "")
	case "setBreakpoints":
		var a struct {
			Source      dap.Source             `json:"source"`
			Breakpoints []dap.SourceBreakpoint `json:"breakpoints"`
		}
		_ = json.Unmarshal(req.Arguments, &a)
		var lines []int
		var out []dap.Breakpoint
		for i, b := range a.Breakpoints {
			lines = append(lines, b.Line)
			out = append(out, dap.Breakpoint{ID: i + 1, Verified: true, Line: b.Line})
		}
		f.breakpoints[a.Source.Path] = lines
		f.reply(req, map[string]any{"breakpoints": out}, "")
	case "configurationDone":
		f.reply(req, nil, "")
		f.event("output", dap.OutputEvent{Category: "stdout", Output: "running " + f.program + "\n"})
		if f.stopOnEntry {
			f.stop(1, "entry")
		} else {
			f.run(1)
		}
	case "threads":
		f.reply(req, map[string]any{"threads": []dap.Thread{{ID: 1, Name: "main"}}}, "")
	case "stackTrace":
		frames := []dap.StackFrame{}
		if f.line > 0 {
			frames = append(frames, dap.StackFrame{ID: 1, Name: "main", Source: &dap.Source{Path: f.program}, Line: f.line, Column: 1})
		}
		f.reply(req, map[string]any{"stackFrames": frames, "totalFrames": len(frames)}, "")
	case "scopes":
		f.reply(req, map[string]any{"scopes": []dap.Scope{{Name: "Locals", VariablesReference: 1}}}, "")
	case "variables":
		f.reply(req, map[string]any{"variables": []dap.Variable{{Name: "line", Value: fmt.Sprint(f.line), Type: "int"}}}, "")
	case "evaluate":
		expr, _ := args["expression"].(string)
		f.reply(req, map[string]any{"result": "evaluated " + expr, "variablesReference": 0}, "")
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
func (f *fake) run(from int) {
	for l := from; l <= f.lines; l++ {
		if slices.Contains(f.breakpoints[f.program], l) {
			f.stop(l, "breakpoint")
			return
		}
	}
	f.finish()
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
