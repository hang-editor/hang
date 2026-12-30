// Package agent runs a coding agent that speaks the Agent Client
// Protocol (ACP) over its standard input and output: hang starts it,
// opens a session in a folder and sends it prompts, and the agent streams
// back its messages and tool calls. The agent reads and writes files and
// asks for permissions through a Host, so the editor decides what it
// sees and what it changes.
package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"

	acp "github.com/coder/acp-go-sdk"
)

// Config is an agent hang can start.
type Config struct {
	// Name is how hang calls it, as "claude".
	Name string
	// Command is the program and its arguments, as ["claude-code-acp"].
	Command []string
	// Env is added to hang's environment for the agent.
	Env []string
}

// Installed reports whether the agent's program is on the PATH.
func (c Config) Installed() bool {
	if len(c.Command) == 0 {
		return false
	}
	_, err := exec.LookPath(c.Command[0])
	return err == nil
}

// Host is the editor's side: the agent reads files through it, so it
// sees unsaved changes, writes through it, so the editor can show the
// change for review, and asks it for permissions. Each method is called
// on the connection's goroutine and may block until the user decides.
type Host interface {
	// ReadFile returns a file's text, or lines of it: limit lines from
	// line (counted from 1) when they are positive.
	ReadFile(path string, line, limit int) (string, error)
	// WriteFile replaces a file's text, or refuses with an error saying
	// why (such as the user rejecting the change).
	WriteFile(ctx context.Context, path, text string) error
	// Permission asks the user to choose one of options for a tool call;
	// false means the user declined to choose.
	Permission(ctx context.Context, tool string, options []Option) (id string, ok bool)
}

// Option is a choice in a permission request.
type Option struct {
	ID   string
	Name string
	// Kind is allow_once, allow_always, reject_once or reject_always.
	Kind string
}

// An Event is what the agent sends while it works on a prompt: one of
// Text, ToolCall, Plan and Done.
type Event interface{ event() }

// Text is a piece of the agent's message, or of its thoughts.
type Text struct {
	Text    string
	Thought bool
}

// ToolCall is a tool call starting or changing: Title and Kind are set
// when known, Status is pending, in_progress, completed or failed.
type ToolCall struct {
	ID, Title, Kind, Status string
	// Paths are the files it works on, when the agent says.
	Paths []string
}

// Plan is the agent's plan, replacing the last one.
type Plan struct{ Entries []PlanEntry }

// PlanEntry is a step of a plan; Status is pending, in_progress or
// completed.
type PlanEntry struct{ Content, Status string }

// Done ends a prompt: Reason is end_turn, max_tokens,
// max_turn_requests, refusal or cancelled, or Err says what failed.
type Done struct {
	Reason string
	Err    error
}

func (Text) event()     {}
func (ToolCall) event() {}
func (Plan) event()     {}
func (Done) event()     {}

// Session is a running agent with one session open.
type Session struct {
	// Agent is the name and version the agent gives, or the config's name.
	Agent string

	cmd    *exec.Cmd
	conn   *acp.ClientSideConnection
	id     acp.SessionId
	events chan Event
	stderr *tail

	mu     sync.Mutex
	cancel context.CancelFunc // the running prompt's, or nil
}

// Start runs the agent in dir, initializes it and opens a session there.
// Events of every prompt arrive on Events, in order.
func Start(ctx context.Context, cfg Config, dir string, host Host) (*Session, error) {
	if len(cfg.Command) == 0 {
		return nil, errors.New("the agent " + cfg.Name + " has no command")
	}
	cmd := exec.Command(cfg.Command[0], cfg.Command[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), cfg.Env...)
	newProcessGroup(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	s := &Session{Agent: cfg.Name, cmd: cmd, events: make(chan Event, 256), stderr: &tail{}}
	cmd.Stderr = s.stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s.conn = acp.NewClientSideConnection(&client{s: s, host: host}, in, out)
	// The connection logs to the default logger, which would write over
	// the editor's screen.
	s.conn.SetLogger(slog.New(slog.DiscardHandler))
	init, err := s.conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion:    acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{Fs: acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true}},
		ClientInfo:         &acp.Implementation{Name: "hang", Version: Version},
	})
	if err != nil {
		s.Close()
		return nil, s.failed("starting", err)
	}
	if i := init.AgentInfo; i != nil && i.Name != "" {
		s.Agent = strings.TrimSpace(i.Name + " " + i.Version)
	}
	sess, err := s.conn.NewSession(ctx, acp.NewSessionRequest{Cwd: dir, McpServers: []acp.McpServer{}})
	if err != nil {
		s.Close()
		return nil, s.failed("opening a session", err)
	}
	s.id = sess.SessionId
	return s, nil
}

// Version is the client version hang gives agents; the app sets it.
var Version = "dev"

// failed says what failed, with the end of what the agent wrote to its
// standard error, which often says why (not signed in, a bad flag).
func (s *Session) failed(doing string, err error) error {
	msg := fmt.Sprintf("%s %s: %v", s.Agent, doing, err)
	if t := strings.TrimSpace(s.stderr.String()); t != "" {
		msg += " (" + t + ")"
	}
	return errors.New(msg)
}

// Events are the events of the session's prompts.
func (s *Session) Events() <-chan Event { return s.events }

// Prompt sends text to the agent. Its events, ending with Done, arrive on
// Events; one prompt runs at a time.
func (s *Session) Prompt(text string) error {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return errors.New(s.Agent + " is still working on the last prompt")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.mu.Unlock()
	go func() {
		resp, err := s.conn.Prompt(ctx, acp.PromptRequest{SessionId: s.id, Prompt: []acp.ContentBlock{acp.TextBlock(text)}})
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
		cancel()
		if err != nil {
			s.events <- Done{Err: s.failed("prompt", err)}
			return
		}
		s.events <- Done{Reason: string(resp.StopReason)}
	}()
	return nil
}

// Working reports whether a prompt is running.
func (s *Session) Working() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancel != nil
}

// Cancel asks the agent to stop working on the prompt; it ends it with
// Done, Reason cancelled.
func (s *Session) Cancel() {
	if !s.Working() {
		return
	}
	_ = s.conn.Cancel(context.Background(), acp.CancelNotification{SessionId: s.id})
}

// Close stops the agent and what it started.
func (s *Session) Close() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if s.cmd.Process != nil {
		killProcessGroup(s.cmd)
		_ = s.cmd.Wait()
	}
}

// client answers the agent's requests.
type client struct {
	s    *Session
	host Host
}

func (c *client) ReadTextFile(ctx context.Context, p acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	line, limit := 0, 0
	if p.Line != nil {
		line = int(*p.Line)
	}
	if p.Limit != nil {
		limit = int(*p.Limit)
	}
	text, err := c.host.ReadFile(p.Path, line, limit)
	return acp.ReadTextFileResponse{Content: text}, err
}

func (c *client) WriteTextFile(ctx context.Context, p acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, c.host.WriteFile(ctx, p.Path, p.Content)
}

func (c *client) RequestPermission(ctx context.Context, p acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	var opts []Option
	for _, o := range p.Options {
		opts = append(opts, Option{ID: string(o.OptionId), Name: o.Name, Kind: string(o.Kind)})
	}
	title := string(p.ToolCall.ToolCallId)
	if t, ok := p.ToolCall.Title.Value(); ok && t != "" {
		title = t
	}
	id, ok := c.host.Permission(ctx, title, opts)
	if !ok {
		return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeCancelled()}, nil
	}
	return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(acp.PermissionOptionId(id))}, nil
}

func (c *client) SessionUpdate(ctx context.Context, n acp.SessionNotification) error {
	u := n.Update
	switch {
	case u.AgentMessageChunk != nil:
		if t := u.AgentMessageChunk.Content.Text; t != nil {
			c.s.events <- Text{Text: t.Text}
		}
	case u.AgentThoughtChunk != nil:
		if t := u.AgentThoughtChunk.Content.Text; t != nil {
			c.s.events <- Text{Text: t.Text, Thought: true}
		}
	case u.ToolCall != nil:
		t := u.ToolCall
		c.s.events <- ToolCall{ID: string(t.ToolCallId), Title: t.Title, Kind: string(t.Kind), Status: string(t.Status), Paths: paths(t.Locations)}
	case u.ToolCallUpdate != nil:
		t := u.ToolCallUpdate
		e := ToolCall{ID: string(t.ToolCallId)}
		if v, ok := t.Title.Value(); ok {
			e.Title = v
		}
		if v, ok := t.Kind.Value(); ok {
			e.Kind = string(v)
		}
		if v, ok := t.Status.Value(); ok {
			e.Status = string(v)
		}
		if v, ok := t.Locations.Value(); ok {
			e.Paths = paths(v)
		}
		c.s.events <- e
	case u.Plan != nil:
		var p Plan
		for _, e := range u.Plan.Entries {
			p.Entries = append(p.Entries, PlanEntry{Content: e.Content, Status: string(e.Status)})
		}
		c.s.events <- p
	}
	return nil
}

func paths(ls []acp.ToolCallLocation) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Path)
	}
	return out
}

// hang offers no terminals and no elicitation: it does not announce
// them, so agents should not ask.
func (c *client) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalCreate)
}
func (c *client) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalKill)
}
func (c *client) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalRelease)
}
func (c *client) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalOutput)
}
func (c *client) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, acp.NewMethodNotFound(acp.ClientMethodTerminalWaitForExit)
}
func (c *client) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{}, acp.NewMethodNotFound(acp.ClientMethodElicitationCreate)
}
func (c *client) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return nil
}

// tail keeps the end of what a program writes.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2048 {
		t.buf = t.buf[len(t.buf)-2048:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

var _ io.Writer = (*tail)(nil)
