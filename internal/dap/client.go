package dap

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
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
}

// Start runs the adapter. Its events arrive on Events until it exits.
func Start(cfg Config) (*Client, error) {
	if len(cfg.Command) == 0 {
		return nil, fmt.Errorf("debug adapter %s has no command", cfg.Name)
	}
	cmd := exec.Command(cfg.Command[0], cfg.Command[1:]...)
	cmd.Env = append(os.Environ(), cfg.Env...)
	cmd.Dir = cfg.Dir
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting debug adapter %s: %w", cfg.Name, err)
	}
	c := &Client{cfg: cfg, cmd: cmd, w: in, pend: map[int]chan *Message{}, events: make(chan Event, 64), done: make(chan struct{})}
	go c.read(bufio.NewReader(out))
	return c, nil
}

// Events are the adapter's events; the channel closes when it exits.
func (c *Client) Events() <-chan Event { return c.events }

// Done is closed when the adapter has exited.
func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) read(r *bufio.Reader) {
	defer func() {
		_ = c.cmd.Wait()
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
			// Reverse requests (runInTerminal, startDebugging) are not
			// supported yet: say so, so the adapter does not wait.
			c.send(&Message{Type: "response", RequestSeq: m.Seq, Command: m.Command, Success: false, Message: "hang does not support " + m.Command + " yet"})
		}
	}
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
				return fmt.Errorf("%s: debug adapter %s exited", command, c.cfg.Name)
			}
			if !resp.Success {
				if resp.Message == "" {
					resp.Message = "failed"
				}
				return fmt.Errorf("%s: %s", command, resp.Message)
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
	_ = c.w.Close()
	select {
	case <-c.done:
	case <-time.After(time.Second):
		_ = c.cmd.Process.Kill()
		<-c.done
	}
}
