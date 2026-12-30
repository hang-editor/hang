package dap

import "context"

// Capabilities are the parts of the adapter's capabilities hang uses.
type Capabilities struct {
	SupportsConfigurationDoneRequest bool `json:"supportsConfigurationDoneRequest"`
	SupportsTerminateRequest         bool `json:"supportsTerminateRequest"`
	SupportsConditionalBreakpoints   bool `json:"supportsConditionalBreakpoints"`
	SupportsExceptionInfoRequest     bool `json:"supportsExceptionInfoRequest"`
	// ExceptionBreakpointFilters are the kinds of exceptions it can stop
	// at, such as raised and uncaught ones.
	ExceptionBreakpointFilters []ExceptionFilter `json:"exceptionBreakpointFilters"`
}

// ExceptionFilter is a kind of exception the adapter can stop at;
// Default ones are on unless the client says otherwise.
type ExceptionFilter struct {
	Filter  string `json:"filter"`
	Label   string `json:"label"`
	Default bool   `json:"default,omitempty"`
}

// Source is a file the program runs.
type Source struct {
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
}

// Breakpoint is a breakpoint as the adapter set it.
type Breakpoint struct {
	ID       int    `json:"id,omitempty"`
	Verified bool   `json:"verified"`
	Line     int    `json:"line,omitempty"`
	Message  string `json:"message,omitempty"`
}

// BreakpointEvent says the adapter changed a breakpoint: verified it
// later, moved it or removed it.
type BreakpointEvent struct {
	Reason     string     `json:"reason"`
	Breakpoint Breakpoint `json:"breakpoint"`
}

// SourceBreakpoint asks for a breakpoint on a line, from 1.
type SourceBreakpoint struct {
	Line      int    `json:"line"`
	Condition string `json:"condition,omitempty"`
	// LogMessage makes it log, its {expressions} filled in, instead of
	// stopping.
	LogMessage string `json:"logMessage,omitempty"`
	// HitCondition makes it stop only at some hits, such as "3" or ">= 3".
	HitCondition string `json:"hitCondition,omitempty"`
}

// Thread is a thread of the program.
type Thread struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// StackFrame is a frame of a thread's stack; lines and columns from 1.
type StackFrame struct {
	ID     int     `json:"id"`
	Name   string  `json:"name"`
	Source *Source `json:"source,omitempty"`
	Line   int     `json:"line"`
	Column int     `json:"column"`
}

// Scope is a group of variables in a frame, as its locals.
type Scope struct {
	Name               string `json:"name"`
	VariablesReference int    `json:"variablesReference"`
	Expensive          bool   `json:"expensive,omitempty"`
}

// Variable is a variable's value; a VariablesReference above 0 has
// children.
type Variable struct {
	Name               string `json:"name"`
	Value              string `json:"value"`
	Type               string `json:"type,omitempty"`
	VariablesReference int    `json:"variablesReference"`
}

// StoppedEvent is the body of a stopped event.
type StoppedEvent struct {
	Reason      string `json:"reason"`
	ThreadID    int    `json:"threadId"`
	Description string `json:"description,omitempty"`
	Text        string `json:"text,omitempty"`
}

// OutputEvent is the body of an output event.
type OutputEvent struct {
	Category string `json:"category,omitempty"`
	Output   string `json:"output"`
}

// ExitedEvent is the body of an exited event.
type ExitedEvent struct {
	ExitCode int `json:"exitCode"`
}

// Initialize introduces hang and keeps the adapter's capabilities.
func (c *Client) Initialize(ctx context.Context) error {
	return c.Request(ctx, "initialize", map[string]any{
		"clientID": "hang", "clientName": "hang", "adapterID": c.cfg.Name,
		"linesStartAt1": true, "columnsStartAt1": true, "pathFormat": "path",
		"supportsRunInTerminalRequest":  c.cfg.RunInTerminal != nil,
		"supportsStartDebuggingRequest": c.cfg.StartDebugging != nil,
	}, &c.Capabilities)
}

// Launch starts the program with adapter-specific arguments. The request
// is sent at once; the returned function waits for the answer, which some
// adapters give only after configurationDone.
func (c *Client) Launch(ctx context.Context, args map[string]any) func() error {
	return c.Send(ctx, "launch", args, nil)
}

// Attach connects to a running program, as Launch starts one.
func (c *Client) Attach(ctx context.Context, args map[string]any) func() error {
	return c.Send(ctx, "attach", args, nil)
}

// SetBreakpoints replaces the breakpoints in a file.
func (c *Client) SetBreakpoints(ctx context.Context, path string, bps []SourceBreakpoint) ([]Breakpoint, error) {
	var res struct {
		Breakpoints []Breakpoint `json:"breakpoints"`
	}
	if bps == nil {
		bps = []SourceBreakpoint{}
	}
	err := c.Request(ctx, "setBreakpoints", map[string]any{"source": Source{Path: path}, "breakpoints": bps}, &res)
	return res.Breakpoints, err
}

// ConfigurationDone says the breakpoints are set, when the adapter wants
// to know.
// ExceptionInfo is what an exception a thread stopped at is.
type ExceptionInfo struct {
	ExceptionID string `json:"exceptionId"`
	Description string `json:"description,omitempty"`
}

// Exception asks which exception a thread stopped at.
func (c *Client) Exception(ctx context.Context, thread int) (ExceptionInfo, error) {
	var res ExceptionInfo
	err := c.Request(ctx, "exceptionInfo", map[string]any{"threadId": thread}, &res)
	return res, err
}

// SetExceptionBreakpoints makes the program stop at the exceptions of
// these filters only.
func (c *Client) SetExceptionBreakpoints(ctx context.Context, filters []string) error {
	if filters == nil {
		filters = []string{}
	}
	return c.Request(ctx, "setExceptionBreakpoints", map[string]any{"filters": filters}, nil)
}

func (c *Client) ConfigurationDone(ctx context.Context) error {
	if !c.Capabilities.SupportsConfigurationDoneRequest {
		return nil
	}
	return c.Request(ctx, "configurationDone", nil, nil)
}

// Threads lists the program's threads.
func (c *Client) Threads(ctx context.Context) ([]Thread, error) {
	var res struct {
		Threads []Thread `json:"threads"`
	}
	err := c.Request(ctx, "threads", nil, &res)
	return res.Threads, err
}

// StackTrace lists a thread's frames, innermost first.
func (c *Client) StackTrace(ctx context.Context, thread int) ([]StackFrame, error) {
	var res struct {
		StackFrames []StackFrame `json:"stackFrames"`
	}
	err := c.Request(ctx, "stackTrace", map[string]any{"threadId": thread}, &res)
	return res.StackFrames, err
}

// Scopes lists a frame's scopes.
func (c *Client) Scopes(ctx context.Context, frame int) ([]Scope, error) {
	var res struct {
		Scopes []Scope `json:"scopes"`
	}
	err := c.Request(ctx, "scopes", map[string]any{"frameId": frame}, &res)
	return res.Scopes, err
}

// Variables lists the variables behind a reference.
func (c *Client) Variables(ctx context.Context, ref int) ([]Variable, error) {
	var res struct {
		Variables []Variable `json:"variables"`
	}
	err := c.Request(ctx, "variables", map[string]any{"variablesReference": ref}, &res)
	return res.Variables, err
}

// Evaluate evaluates an expression in a frame (-1 for none; adapters
// such as js-debug number frames from 0).
func (c *Client) Evaluate(ctx context.Context, expr string, frame int) (string, error) {
	var res struct {
		Result string `json:"result"`
	}
	// "watch", not "repl": in lldb-dap's console a name can be an lldb
	// command, and the answer is lldb's printout.
	args := map[string]any{"expression": expr, "context": "watch"}
	if frame >= 0 {
		args["frameId"] = frame
	}
	err := c.Request(ctx, "evaluate", args, &res)
	return res.Result, err
}

// Continue, Next, StepIn, StepOut and Pause drive a thread.
func (c *Client) Continue(ctx context.Context, thread int) error {
	return c.Request(ctx, "continue", map[string]any{"threadId": thread}, nil)
}

func (c *Client) Next(ctx context.Context, thread int) error {
	return c.Request(ctx, "next", map[string]any{"threadId": thread}, nil)
}

func (c *Client) StepIn(ctx context.Context, thread int) error {
	return c.Request(ctx, "stepIn", map[string]any{"threadId": thread}, nil)
}

func (c *Client) StepOut(ctx context.Context, thread int) error {
	return c.Request(ctx, "stepOut", map[string]any{"threadId": thread}, nil)
}

func (c *Client) Pause(ctx context.Context, thread int) error {
	return c.Request(ctx, "pause", map[string]any{"threadId": thread}, nil)
}

// Disconnect ends the session, terminating the program it launched.
func (c *Client) Disconnect(ctx context.Context) error {
	return c.Request(ctx, "disconnect", map[string]any{"terminateDebuggee": true}, nil)
}
