package dap

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config says how to start a debug adapter.
type Config struct {
	// Name names the adapter in messages.
	Name string
	// Command is the program and its arguments; it speaks DAP on its
	// standard input and output.
	Command []string
	// Env is added to hang's environment, as KEY=value.
	Env []string
	// Dir is where it runs.
	Dir string
	// PortArg, when set, makes the adapter listen on TCP instead of
	// speaking on its standard input and output: these arguments are
	// added to Command with {} replaced by a free port, and hang connects
	// to it, as Helix's port-arg (Delve: "-l 127.0.0.1:{}").
	PortArg string
	// RunInTerminal, when set, runs a program the adapter asks for in a
	// terminal (the runInTerminal reverse request) and gives its process
	// id; without it, hang tells adapters it cannot.
	RunInTerminal func(RunInTerminalArgs) (pid int, err error)
	// StartDebugging, when set, starts a child session the adapter asks
	// for (the startDebugging reverse request), with Child; an error is
	// the adapter's answer. It is called on the reading goroutine and
	// must not wait for the adapter.
	StartDebugging func(StartDebuggingArgs) error
}

// StartDebuggingArgs is the session the adapter asks to start: a launch
// or attach request with these arguments, sent to a child session.
type StartDebuggingArgs struct {
	Configuration map[string]any `json:"configuration"`
	Request       string         `json:"request"`
}

// RunInTerminalArgs is what the adapter asks to run.
type RunInTerminalArgs struct {
	// Kind is "integrated" or "external"; hang uses its own terminal
	// either way.
	Kind  string   `json:"kind,omitempty"`
	Title string   `json:"title,omitempty"`
	Cwd   string   `json:"cwd"`
	Args  []string `json:"args"`
	// Env is added to the environment; a nil value removes the variable.
	Env map[string]*string `json:"env,omitempty"`
}

// Event is an event the adapter sent, as "stopped" or "output".
type Event struct {
	Name string
	Body json.RawMessage
}

// Client talks to one debug adapter.
type Client struct {
	cfg    Config
	cmd    *exec.Cmd
	w      io.WriteCloser
	mu     sync.Mutex // guards seq, pend, exited and writing
	seq    int
	exited bool
	pend   map[int]chan *Message
	events chan Event
	done   chan struct{}
	err    error
	// Capabilities are what the adapter answered to initialize.
	Capabilities Capabilities
	stderr       *tailBuffer
	// waited is closed once the adapter process was waited for, when
	// dialing did it.
	waited chan struct{}
	// exitErr is how the adapter process ended, once it was waited for.
	exitErr error
	// addr is the adapter's address when it listens on TCP.
	addr string
}

// Child connects a new session to the same adapter, for startDebugging:
// a new connection to an adapter on TCP, which serves each connection as
// a session (as js-debug does), else a new process of it. A child over
// TCP owns only its connection; closing it leaves the adapter running.
// startDebugging answers the child's own requests for children.
func (c *Client) Child(startDebugging func(StartDebuggingArgs) error) (*Client, error) {
	cfg := c.cfg
	cfg.StartDebugging = startDebugging
	if c.addr == "" {
		return Start(cfg)
	}
	conn, err := net.DialTimeout("tcp", c.addr, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("connecting a child session to debug adapter %s: %w", c.cfg.Name, err)
	}
	child := &Client{cfg: cfg, w: conn, pend: map[int]chan *Message{}, events: make(chan Event, 64), done: make(chan struct{}), stderr: &tailBuffer{}}
	go child.read(bufio.NewReader(conn))
	return child, nil
}

// Start runs the adapter. Its events arrive on Events until it exits.
func Start(cfg Config) (*Client, error) {
	if len(cfg.Command) == 0 {
		return nil, fmt.Errorf("debug adapter %s has no command", cfg.Name)
	}
	args := slices.Clone(cfg.Command[1:])
	port := 0
	if cfg.PortArg != "" {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, fmt.Errorf("finding a port for debug adapter %s: %w", cfg.Name, err)
		}
		port = l.Addr().(*net.TCPAddr).Port
		l.Close()
		for _, a := range strings.Fields(cfg.PortArg) {
			args = append(args, strings.ReplaceAll(a, "{}", strconv.Itoa(port)))
		}
	}
	cmd := exec.Command(cfg.Command[0], args...)
	cmd.Env = append(os.Environ(), cfg.Env...)
	cmd.Dir = cfg.Dir
	ownGroup(cmd) // so ending it ends what it started: Delve's debugserver and program
	stderr := &tailBuffer{}
	cmd.Stderr = stderr
	var in io.WriteCloser
	var out io.Reader
	if port == 0 {
		var err error
		if in, err = cmd.StdinPipe(); err != nil {
			return nil, err
		}
		if out, err = cmd.StdoutPipe(); err != nil {
			return nil, err
		}
	} else {
		cmd.Stdout = stderr
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting debug adapter %s: %w", cfg.Name, err)
	}
	c := &Client{cfg: cfg, cmd: cmd, pend: map[int]chan *Message{}, events: make(chan Event, 64), done: make(chan struct{}), stderr: stderr}
	if port != 0 {
		conn, err := dialRetrying(fmt.Sprintf("127.0.0.1:%d", port), 10*time.Second, c)
		if err != nil {
			killGroup(cmd)
			_ = cmd.Wait()
			return nil, fmt.Errorf("connecting to debug adapter %s: %w%s", cfg.Name, err, stderr.note())
		}
		in, out = conn, conn
		c.addr = fmt.Sprintf("127.0.0.1:%d", port)
	}
	c.w = in
	go c.read(bufio.NewReader(out))
	return c, nil
}

// dialRetrying connects to an adapter that is still starting, giving up
// when it exits or the time is over.
func dialRetrying(addr string, within time.Duration, c *Client) (net.Conn, error) {
	exited := make(chan struct{})
	go func() {
		c.exitErr = c.cmd.Wait()
		close(exited)
	}()
	deadline := time.Now().Add(within)
	for {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.waited = exited
			return conn, nil
		}
		select {
		case <-exited:
			return nil, fmt.Errorf("it exited before listening")
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return nil, err
		}
	}
}

// tailBuffer keeps the end of what an adapter writes to its error output,
// to say why it failed.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

// note is the last line written, as ": line", or "".
func (t *tailBuffer) note() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return ": " + last
	}
	return ""
}

// ExitNote says how the adapter ended, once Events closed: its exit
// status when it failed and the last line of its error output, or "".
func (c *Client) ExitNote() string {
	note := c.stderr.note()
	if c.exitErr != nil {
		note = " (" + c.exitErr.Error() + ")" + note
	}
	return note
}

// Events are the adapter's events; the channel closes when it exits.
func (c *Client) Events() <-chan Event { return c.events }

// Done is closed when the adapter has exited.
func (c *Client) Done() <-chan struct{} { return c.done }

// Pid is the adapter's process id, or 0 for a child session that only
// connects to its parent's adapter.
func (c *Client) Pid() int {
	if c.cmd == nil || c.cmd.Process == nil {
		return 0
	}
	return c.cmd.Process.Pid
}

func (c *Client) read(r *bufio.Reader) {
	defer func() {
		if c.cmd == nil { // a child's connection
			_ = c.w.Close()
		} else if c.waited != nil {
			_ = c.w.Close() // the connection: the adapter may live on
			select {
			case <-c.waited:
			case <-time.After(time.Second):
				killGroup(c.cmd)
				<-c.waited
			}
		} else {
			c.exitErr = c.cmd.Wait()
		}
		if c.cmd != nil {
			killGroup(c.cmd) // what it started and left behind
		}
		c.mu.Lock()
		c.exited = true
		for seq, ch := range c.pend {
			close(ch)
			delete(c.pend, seq)
		}
		c.mu.Unlock()
		close(c.events)
		close(c.done)
	}()
	for {
		m, err := ReadMessage(r)
		if err != nil {
			c.err = err
			return
		}
		switch m.Type {
		case "response":
			c.mu.Lock()
			ch := c.pend[m.RequestSeq]
			delete(c.pend, m.RequestSeq)
			c.mu.Unlock()
			if ch != nil {
				ch <- m
			}
		case "event":
			c.events <- Event{m.Event, m.Body}
		case "request":
			if m.Command == "runInTerminal" && c.cfg.RunInTerminal != nil {
				go c.runInTerminal(m)
				continue
			}
			if m.Command == "startDebugging" && c.cfg.StartDebugging != nil {
				c.startDebugging(m)
				continue
			}
			// Other reverse requests are not supported: say so, so the
			// adapter does not wait.
			c.send(&Message{Type: "response", RequestSeq: m.Seq, Command: m.Command, Success: false, Message: "hang does not support " + m.Command + " yet"})
		}
	}
}

// startDebugging answers the adapter's startDebugging request.
func (c *Client) startDebugging(req *Message) {
	resp := &Message{Type: "response", RequestSeq: req.Seq, Command: req.Command}
	var args StartDebuggingArgs
	err := json.Unmarshal(req.Arguments, &args)
	if err == nil && args.Request != "launch" && args.Request != "attach" {
		err = fmt.Errorf("startDebugging asks for a %q request, not launch or attach", args.Request)
	}
	if err == nil {
		err = c.cfg.StartDebugging(args)
	}
	if err != nil {
		resp.Message = err.Error()
	} else {
		resp.Success = true
	}
	_ = c.send(resp)
}

// runInTerminal answers the adapter's runInTerminal request.
func (c *Client) runInTerminal(req *Message) {
	resp := &Message{Type: "response", RequestSeq: req.Seq, Command: req.Command}
	var args RunInTerminalArgs
	err := json.Unmarshal(req.Arguments, &args)
	if err == nil && len(args.Args) == 0 {
		err = fmt.Errorf("runInTerminal has no program to run")
	}
	var pid int
	if err == nil {
		pid, err = c.cfg.RunInTerminal(args)
	}
	if err != nil {
		resp.Message = err.Error()
	} else {
		resp.Success = true
		resp.Body, _ = json.Marshal(map[string]int{"processId": pid})
	}
	_ = c.send(resp)
}

func (c *Client) send(m *Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	m.Seq = c.seq
	return WriteMessage(c.w, m)
}

// Request sends a request and waits for its response, decoding its body
// into result when result is not nil.
func (c *Client) Request(ctx context.Context, command string, args, result any) error {
	return c.Send(ctx, command, args, result)()
}

// Send sends a request at once and returns a function that waits for its
// response, for requests whose answer comes after later requests (launch
// is answered after configurationDone by some adapters).
func (c *Client) Send(ctx context.Context, command string, args, result any) func() error {
	var raw json.RawMessage
	if args != nil {
		data, err := json.Marshal(args)
		if err != nil {
			return func() error { return err }
		}
		raw = data
	}
	ch := make(chan *Message, 1)
	c.mu.Lock()
	if c.exited {
		c.mu.Unlock()
		return func() error { return fmt.Errorf("%s: debug adapter %s exited", command, c.cfg.Name) }
	}
	c.seq++
	m := &Message{Seq: c.seq, Type: "request", Command: command, Arguments: raw}
	c.pend[m.Seq] = ch
	err := WriteMessage(c.w, m)
	c.mu.Unlock()
	if err != nil {
		return func() error { return fmt.Errorf("%s: %w", command, err) }
	}
	return func() error {
		select {
		case resp, ok := <-ch:
			if !ok {
				return fmt.Errorf("%s: debug adapter %s exited%s", command, c.cfg.Name, c.stderr.note())
			}
			if !resp.Success {
				return fmt.Errorf("%s: %s", command, errorText(resp))
			}
			if result != nil && len(resp.Body) > 0 {
				return json.Unmarshal(resp.Body, result)
			}
			return nil
		case <-ctx.Done():
			c.mu.Lock()
			delete(c.pend, m.Seq)
			c.mu.Unlock()
			return fmt.Errorf("%s: %w", command, ctx.Err())
		}
	}
}

// Close ends the adapter: it closes its input and, when it has not
// exited a second later, kills it.
func (c *Client) Close() {
	// What it started, before it exits and they lose their parent.
	var started []int
	if c.cmd != nil && c.cmd.Process != nil {
		started = descendants(c.cmd.Process.Pid)
	}
	_ = c.w.Close()
	if c.cmd == nil { // a child's connection: the adapter goes on
		<-c.done
		return
	}
	select {
	case <-c.done:
	case <-time.After(time.Second):
		killGroup(c.cmd)
		<-c.done
	}
	killAll(started)
}

// errorText is what a failed response says: its message and the details
// adapters put in body.error.format, with its {variables} filled in.
func errorText(resp *Message) string {
	var body struct {
		Error struct {
			Format    string            `json:"format"`
			Variables map[string]string `json:"variables"`
		} `json:"error"`
	}
	_ = json.Unmarshal(resp.Body, &body)
	detail := body.Error.Format
	for k, v := range body.Error.Variables {
		detail = strings.ReplaceAll(detail, "{"+k+"}", v)
	}
	switch {
	case detail != "" && resp.Message != "" && !strings.Contains(detail, resp.Message):
		return resp.Message + ": " + detail
	case detail != "":
		return detail
	case resp.Message != "":
		return resp.Message
	}
	return "failed"
}
