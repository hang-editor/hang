// Package agent runs a coding agent that speaks the Agent Client
// Protocol (ACP) over its standard input and output: hang starts it,
// opens a session in a folder and sends it prompts, and the agent streams
// back its messages and tool calls. The agent reads and writes files and
// asks for permissions through a Host, so the editor decides what it
// sees and what it changes.
package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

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
	// MCP are MCP servers the agent is to use in the session, as hang
	// itself.
	MCP []MCPServer
}

// MCPServer is an MCP server an agent starts, over standard input and
// output.
type MCPServer struct {
	Name    string
	Command []string
	// Env is NAME=value pairs for it.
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
	// Permission asks the user to choose one of a request's options;
	// false means the user declined to choose.
	Permission(ctx context.Context, p Permission) (id string, ok bool)
	// Ask asks the user to fill in a form: the answers by field key,
	// fields left out unanswered; false means the user declined.
	Ask(ctx context.Context, f Form) (answers map[string]any, ok bool)
}

// Form is what an agent asks the user, such as Claude Code's questions
// with choices: a message and fields, in order.
type Form struct {
	Message string
	Fields  []Field
}

// Field is one answer of a form. Kind is "choice" (one of Options),
// "choices" (any of them), "text", "number", "integer" or "bool".
type Field struct {
	Key, Title, Description, Kind string
	Options                       []Choice
	Required                      bool
}

// Choice is an option of a field: Value is the answer, Title what is
// shown.
type Choice struct{ Value, Title, Description string }

// Permission is what an agent asks to do: a tool call, with the changes
// it would make to files and what it would run, so the user can decide.
type Permission struct {
	// Tool is the tool call's title, as "Edit main.go".
	Tool string
	// Kind is read, edit, delete, move, search, execute, think, fetch or
	// other.
	Kind    string
	Options []Option
	// Diffs are the file changes the call would make.
	Diffs []Diff
	// Input is the tool's input as the agent gives it (JSON), such as a
	// command to run; Text is what else it says about the call.
	Input, Text string
}

// Diff is a change to a file: its text before (empty for a new file)
// and after.
type Diff struct {
	Path, Old, New string
	NewFile        bool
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
	// User marks what the user said, as a loaded session tells it again.
	User bool
}

// ToolCall is a tool call starting or changing: Title and Kind are set
// when known, Status is pending, in_progress, completed or failed.
type ToolCall struct {
	ID, Title, Kind, Status string
	// Paths are the files it works on, when the agent says.
	Paths []string
	// Output is what it gave, such as a command's output, when the
	// agent says: its raw output, else the text of its content.
	Output string
}

// output is a tool call's output: its raw output when that is text,
// else the text of its content without code fences.
func output(raw json.RawMessage, content []acp.ToolCallContent) string {
	var s string
	if len(raw) > 0 && json.Unmarshal(raw, &s) == nil && s != "" {
		return s
	}
	var texts []string
	for _, tc := range content {
		if tc.Content != nil && tc.Content.Content.Text != nil {
			t := tc.Content.Content.Text.Text
			if strings.HasPrefix(t, "```") {
				lines := strings.Split(strings.TrimSpace(t), "\n")
				if len(lines) >= 2 && strings.HasPrefix(lines[len(lines)-1], "```") {
					t = strings.Join(lines[1:len(lines)-1], "\n")
				}
			}
			texts = append(texts, t)
		}
	}
	return strings.Join(texts, "\n")
}

// Plan is one of the agent's plans, replacing the last one of its ID: a
// checklist of Entries, or Markdown, as the plan of a planning mode.
// Plans without an ID (agents that know no IDs) replace each other.
type Plan struct {
	ID       string
	Entries  []PlanEntry
	Markdown string
}

// PlanRemoved says the plan of an ID is done with.
type PlanRemoved struct{ ID string }

func (PlanRemoved) event() {}

// PlanEntry is a step of a plan; Status is pending, in_progress or
// completed.
type PlanEntry struct{ Content, Status string }

// Done ends a prompt: Reason is end_turn, max_tokens,
// max_turn_requests, refusal or cancelled, or Err says what failed.
type Done struct {
	Reason string
	Err    error
}

// ModeChanged says the agent changed its mode by itself, as leaving a
// planning mode once the plan is agreed.
type ModeChanged struct{ ID string }

// Command is a slash command the agent offers, as "/review": a prompt
// that starts with it runs it. Hint says what to give it, if anything.
type Command struct{ Name, Description, Hint string }

// Mode is a way of working an agent offers, such as asking before every
// edit, or planning without changing files.
type Mode struct{ ID, Name, Description string }

// CommandsChanged says the agent's slash commands (Session.Commands)
// changed.
type CommandsChanged struct{}

func (ModeChanged) event()     {}
func (CommandsChanged) event() {}
func (Text) event()            {}
func (ToolCall) event()        {}
func (Plan) event()            {}
func (Done) event()            {}

// Session is a running agent with one session open.
type Session struct {
	// Agent is the name and version the agent gives, or the config's name.
	Agent string

	cmd  *exec.Cmd
	conn *acp.ClientSideConnection
	// exited is closed once the agent's process ended, exitErr then
	// says how.
	exited  chan struct{}
	exitErr error
	// inbound is the context the connection hands notification handlers,
	// which it cancels once it has handled all it received; heard is
	// closed when it is known.
	inbound   atomic.Value
	heard     chan struct{}
	heardOnce sync.Once
	id        acp.SessionId
	events    chan Event
	stderr    *tail

	mu     sync.Mutex
	cancel context.CancelFunc // the running prompt's, or nil

	dir string // the session's folder, for one opened after a sign-in
	// embedded is whether the agent takes files' text in prompts as
	// resources; else it goes into the prompt's text.
	embedded bool
	// modes are the session's ways of working, mode the current one's
	// id; guarded by mu.
	modes []Mode
	mode  string
	// commands are the slash commands the agent offers, guarded by mu.
	commands []Command
	// mcp are the MCP servers each session is given.
	mcp []MCPServer
	// canLoad and canList are whether the agent loads earlier sessions
	// and lists them.
	canLoad, canList bool
	// settings are the session's settings, guarded by mu.
	settings []Setting
}

// Setting is a setting of the session the agent offers, as the model it
// uses: a choice of Values, or on or off when Bool.
type Setting struct {
	ID, Name, Description string
	// Category is what it sets, when the agent says: model, mode,
	// thought_level, ...
	Category string
	// Current is the value's id; "true" or "false" when Bool.
	Current string
	Values  []Value
	Bool    bool
}

// Value is one choice of a Setting.
type Value struct{ ID, Name, Description string }

// Usage is how much of its context the session uses, Used of Size
// tokens, and what it cost so far, when the agent says (Currency "").
type Usage struct {
	Used, Size int64
	Cost       float64
	Currency   string
}

// Notice is something the agent tells about itself, as a setting it
// turned off; Severity is info, warning or error.
type Notice struct{ Title, Description, Severity string }

func (Usage) event()  {}
func (Notice) event() {}

// SettingsChanged says the session's settings (Session.Settings) changed.
type SettingsChanged struct{}

func (SettingsChanged) event() {}

// Settings are the session's settings the agent offers.
func (s *Session) Settings() []Setting {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// Set sets one of the session's settings to the value of an id,
// "true" or "false" for one that is on or off.
func (s *Session) Set(ctx context.Context, id, value string) error {
	var req acp.SetSessionConfigOptionRequest
	var isBool bool
	for _, o := range s.Settings() {
		if o.ID == id {
			isBool = o.Bool
		}
	}
	if isBool {
		req.Boolean = &acp.SetSessionConfigOptionBoolean{SessionId: s.id, ConfigId: acp.SessionConfigId(id), Type: "boolean", Value: value == "true"}
	} else {
		req.ValueId = &acp.SetSessionConfigOptionValueId{SessionId: s.id, ConfigId: acp.SessionConfigId(id), Value: acp.SessionConfigValueId(value)}
	}
	res, err := s.conn.SetSessionConfigOption(ctx, req)
	if err != nil {
		return fmt.Errorf("%s did not change %s: %w", s.Agent, id, err)
	}
	s.setSettings(res.ConfigOptions)
	return nil
}

// setSettings takes the settings the agent sent, if it sent any.
func (s *Session) setSettings(cos []acp.SessionConfigOption) {
	if cos == nil {
		return
	}
	var out []Setting
	for _, co := range cos {
		switch {
		case co.Select != nil:
			c := co.Select
			o := Setting{ID: string(c.Id), Name: c.Name, Current: string(c.CurrentValue)}
			if c.Description != nil {
				o.Description = *c.Description
			}
			if c.Category != nil {
				o.Category = fmt.Sprint(*c.Category)
			}
			var choices []acp.SessionConfigSelectOption
			if c.Options.Ungrouped != nil {
				choices = *c.Options.Ungrouped
			}
			if c.Options.Grouped != nil {
				for _, g := range *c.Options.Grouped {
					choices = append(choices, g.Options...)
				}
			}
			for _, ch := range choices {
				v := Value{ID: string(ch.Value), Name: ch.Name}
				if ch.Description != nil {
					v.Description = *ch.Description
				}
				o.Values = append(o.Values, v)
			}
			out = append(out, o)
		case co.Boolean != nil:
			c := co.Boolean
			o := Setting{ID: string(c.Id), Name: c.Name, Bool: true, Current: fmt.Sprint(c.CurrentValue)}
			if c.Description != nil {
				o.Description = *c.Description
			}
			if c.Category != nil {
				o.Category = fmt.Sprint(*c.Category)
			}
			out = append(out, o)
		}
	}
	s.mu.Lock()
	s.settings = out
	s.mu.Unlock()
}

// Past is an earlier session of the agent's, in the same folder.
type Past struct {
	ID, Title string
	// Updated is when it last changed, if the agent says.
	Updated time.Time
}

// Past lists the agent's earlier sessions in the session's folder,
// the newest first.
func (s *Session) Past(ctx context.Context) ([]Past, error) {
	if !s.canList || !s.canLoad {
		return nil, fmt.Errorf("%s does not offer its earlier sessions", s.Agent)
	}
	var out []Past
	var cursor *string
	for page := 0; page < 10; page++ {
		res, err := s.conn.ListSessions(ctx, acp.ListSessionsRequest{Cwd: &s.dir, Cursor: cursor})
		if err != nil {
			return nil, fmt.Errorf("%s did not list its sessions: %w", s.Agent, err)
		}
		for _, si := range res.Sessions {
			if string(si.SessionId) == string(s.id) {
				continue // this one
			}
			p := Past{ID: string(si.SessionId)}
			if si.Title != nil {
				p.Title = *si.Title
			}
			if si.UpdatedAt != nil {
				p.Updated, _ = time.Parse(time.RFC3339, *si.UpdatedAt)
			}
			out = append(out, p)
		}
		if res.NextCursor == nil || *res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

// Loaded ends Load's events: the conversation told again comes before
// it. Err says why the session was not loaded.
type Loaded struct{ Err error }

func (Loaded) event() {}

// Load continues an earlier session in place of this one: the agent
// tells its conversation again, as events, then Loaded comes; the error
// is Loaded's.
func (s *Session) Load(ctx context.Context, id string) error {
	err := s.load(ctx, id)
	s.events <- Loaded{err}
	return err
}

func (s *Session) load(ctx context.Context, id string) error {
	if !s.canLoad {
		return fmt.Errorf("%s does not load earlier sessions", s.Agent)
	}
	res, err := s.conn.LoadSession(ctx, acp.LoadSessionRequest{SessionId: acp.SessionId(id), Cwd: s.dir, McpServers: s.mcpServers()})
	if err != nil {
		return fmt.Errorf("%s did not load the session: %w", s.Agent, err)
	}
	s.id = acp.SessionId(id)
	s.setModes(res.Modes)
	s.setSettings(res.ConfigOptions)
	return nil
}

// Commands are the slash commands the agent offers now: agents send them
// soon after the session started, and again when they change.
func (s *Session) Commands() []Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commands
}

// mcpServers are the MCP servers of the agent's config, as ACP has them.
func (s *Session) mcpServers() []acp.McpServer {
	out := []acp.McpServer{}
	for _, m := range s.mcp {
		if len(m.Command) == 0 {
			continue
		}
		env := []acp.EnvVariable{}
		for _, kv := range m.Env {
			name, value, _ := strings.Cut(kv, "=")
			env = append(env, acp.EnvVariable{Name: name, Value: value})
		}
		out = append(out, acp.McpServer{Stdio: &acp.McpServerStdio{Name: m.Name, Command: m.Command[0], Args: append([]string{}, m.Command[1:]...), Env: env}})
	}
	return out
}

// Modes are the ways of working the session offers, and the current
// one's id; none when the agent offers no choice.
func (s *Session) Modes() ([]Mode, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modes, s.mode
}

// SetMode changes the session's way of working.
func (s *Session) SetMode(ctx context.Context, id string) error {
	if _, err := s.conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: s.id, ModeId: acp.SessionModeId(id)}); err != nil {
		return fmt.Errorf("%s did not change its mode: %w", s.Agent, err)
	}
	s.mu.Lock()
	s.mode = id
	s.mu.Unlock()
	return nil
}

// Resource is text of a file given with a prompt: all of it, or lines
// From to To (from 1).
type Resource struct {
	Path     string
	Text     string
	From, To int
}

// uri is the resource's file URI, with its lines as a fragment.
func (r Resource) uri() string {
	u := (&url.URL{Scheme: "file", Path: filepath.ToSlash(r.Path)}).String()
	if r.From > 0 {
		u += fmt.Sprintf("#L%d-%d", r.From, r.To)
	}
	return u
}

// blocks are a prompt's content: its text, and the resources as embedded
// resources or, for an agent that takes none, written after the text.
func blocks(text string, files []Resource, embedded bool) []acp.ContentBlock {
	if embedded {
		out := []acp.ContentBlock{acp.TextBlock(text)}
		for _, r := range files {
			out = append(out, acp.ResourceBlock(acp.EmbeddedResourceResource{TextResourceContents: &acp.TextResourceContents{Uri: r.uri(), Text: r.Text}}))
		}
		return out
	}
	var sb strings.Builder
	sb.WriteString(text)
	for _, r := range files {
		where := r.Path
		if r.From > 0 {
			where = fmt.Sprintf("%s, lines %d to %d", r.Path, r.From, r.To)
		}
		fence := "```"
		for strings.Contains(r.Text, fence) {
			fence += "`"
		}
		fmt.Fprintf(&sb, "\n\n%s:\n%s\n%s\n%s", where, fence, strings.TrimSuffix(r.Text, "\n"), fence)
	}
	return []acp.ContentBlock{acp.TextBlock(sb.String())}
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
	s := &Session{Agent: cfg.Name, cmd: cmd, events: make(chan Event, 256), stderr: &tail{}, mcp: cfg.MCP, exited: make(chan struct{}), heard: make(chan struct{})}
	cmd.Stderr = s.stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		s.exitErr = cmd.Wait()
		close(s.exited)
	}()
	s.conn = acp.NewClientSideConnection(&client{s: s, host: host}, in, out)
	// The connection logs to the default logger, which would write over
	// the editor's screen.
	s.conn.SetLogger(slog.New(slog.DiscardHandler))
	init, err := s.conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		// Plans come as plan_update and plan_removed, with IDs, Markdown
		// plans included.
		ClientCapabilities: acp.ClientCapabilities{Fs: acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true}, Plan: &acp.PlanCapabilities{},
			// Questions with choices, as forms (Claude Code's AskUserQuestion).
			Elicitation: &acp.ElicitationCapabilities{Form: &acp.ElicitationFormCapabilities{}},
			// Settings that are on or off come as such, not as a choice of
			// two values.
			Session: &acp.ClientSessionCapabilities{ConfigOptions: &acp.SessionConfigOptionsCapabilities{Boolean: &acp.BooleanConfigOptionCapabilities{}}}},
		ClientInfo: &acp.Implementation{Name: "hang", Version: Version},
	})
	if err != nil {
		s.Close()
		return nil, s.failed("starting", err)
	}
	s.embedded = init.AgentCapabilities.PromptCapabilities.EmbeddedContext
	s.canLoad = init.AgentCapabilities.LoadSession
	s.canList = init.AgentCapabilities.SessionCapabilities.List != nil
	if i := init.AgentInfo; i != nil && i.Name != "" {
		s.Agent = strings.TrimSpace(i.Name + " " + i.Version)
	}
	s.dir = dir
	err = s.open(ctx)
	var re *acp.RequestError
	if err != nil && errors.As(err, &re) && re.Code == authRequired {
		methods := signInMethods(init.AuthMethods)
		if len(methods) == 0 {
			s.Close()
			return nil, fmt.Errorf("%s wants you to sign in first, with its own program, then :agent again", cfg.Name)
		}
		// The agent keeps running for SignIn.
		return s, &SignInNeeded{Agent: cfg.Name, Methods: methods}
	}
	if err != nil {
		s.Close()
		return nil, s.failed("opening a session", err)
	}
	return s, nil
}

// open opens the session in the session's folder.
func (s *Session) open(ctx context.Context) error {
	sess, err := s.conn.NewSession(ctx, acp.NewSessionRequest{Cwd: s.dir, McpServers: s.mcpServers()})
	if err != nil {
		return err
	}
	s.id = sess.SessionId
	s.setModes(sess.Modes)
	s.setSettings(sess.ConfigOptions)
	return nil
}

// setModes takes the session's modes, if the agent offers any.
func (s *Session) setModes(ms *acp.SessionModeState) {
	if ms != nil {
		s.mu.Lock()
		s.modes, s.mode = nil, string(ms.CurrentModeId)
		for _, m := range ms.AvailableModes {
			mode := Mode{ID: string(m.Id), Name: m.Name}
			if m.Description != nil {
				mode.Description = *m.Description
			}
			s.modes = append(s.modes, mode)
		}
		s.mu.Unlock()
	}
}

// SignInNeeded is Start's error when the agent wants a sign-in first.
// Start then returns the session too, still running: SignIn signs in
// with one of the methods (one that is not a Terminal's) and opens it,
// or Close stops it.
type SignInNeeded struct {
	Agent   string
	Methods []SignInMethod
}

func (e *SignInNeeded) Error() string {
	var ways []string
	for _, m := range e.Methods {
		ways = append(ways, m.Label())
	}
	return fmt.Sprintf("%s wants you to sign in first: %s", e.Agent, strings.Join(ways, "; "))
}

// SignInMethod is a way an agent signs in.
type SignInMethod struct {
	ID, Name, Description string
	// Terminal, when set, says the agent signs in when run with these
	// arguments (and Env) in a terminal, where the user answers it,
	// instead of through SignIn.
	Terminal []string
	Env      []string
}

// Label is the method's name and description.
func (m SignInMethod) Label() string {
	if m.Description != "" {
		return m.Name + " (" + m.Description + ")"
	}
	return m.Name
}

// SignIn signs in with a method of SignInNeeded, then opens the session.
// The agent may take a while, opening a browser for the user.
func (s *Session) SignIn(ctx context.Context, id string) error {
	if _, err := s.conn.Authenticate(ctx, acp.AuthenticateRequest{MethodId: acp.AuthMethodId(id)}); err != nil {
		return s.failed("signing in", err)
	}
	if err := s.open(ctx); err != nil {
		return s.failed("opening a session", err)
	}
	return nil
}

// settle waits, once the connection closed, until the notifications
// received before have been handled: the connection fails the requests
// waiting for answers first and handles those notifications after, so
// what an agent said just before its process ended would otherwise
// arrive after the end of the turn. It waits a second at most.
func (s *Session) settle() {
	select {
	case <-s.conn.Done():
	default:
		return // a failed answer, the connection still open
	}
	timeout := time.After(time.Second)
	select {
	case <-s.heard:
	case <-time.After(100 * time.Millisecond):
		return // no notification arrived at all
	}
	select {
	case <-s.inbound.Load().(context.Context).Done():
	case <-timeout:
	}
}

// heardFrom keeps the context of a notification handler, for settle.
func (s *Session) heardFrom(ctx context.Context) {
	s.heardOnce.Do(func() {
		s.inbound.Store(ctx)
		close(s.heard)
	})
}

// Version is the client version hang gives agents; the app sets it.
var Version = "dev"

// failed says what failed, with the end of what the agent wrote to its
// standard error, which often says why (not signed in, a bad flag).
func (s *Session) failed(doing string, err error) error {
	// A request fails as the process ends, a moment before hang hears of
	// its end.
	select {
	case <-s.exited:
	case <-time.After(200 * time.Millisecond):
	}
	if s.Ended() {
		how := "stopped"
		if s.exitErr != nil {
			how += " (" + s.exitErr.Error() + ")"
		}
		msg := fmt.Sprintf("%s %s while %s", s.Agent, how, doing)
		if t := strings.TrimSpace(s.stderr.String()); t != "" {
			msg += ": " + t
		}
		return errors.New(msg)
	}
	msg := fmt.Sprintf("%s %s: %v", s.Agent, doing, err)
	if t := strings.TrimSpace(s.stderr.String()); t != "" {
		msg += " (" + t + ")"
	}
	return errors.New(msg)
}

// Events are the events of the session's prompts.
func (s *Session) Events() <-chan Event { return s.events }

// Prompt sends text to the agent, with the text of files as context. Its
// events, ending with Done, arrive on Events; one prompt runs at a time.
func (s *Session) Prompt(text string, files ...Resource) error {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return errors.New(s.Agent + " is still working on the last prompt")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.mu.Unlock()
	go func() {
		resp, err := s.conn.Prompt(ctx, acp.PromptRequest{SessionId: s.id, Prompt: blocks(text, files, s.embedded)})
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
		cancel()
		if err != nil {
			s.settle()
			err = s.failed("prompt", err)
			if s.Ended() {
				err = errors.New(err.Error() + "; the next prompt starts it again")
			}
			s.events <- Done{Err: err}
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

// Ended reports whether the agent's process has ended.
func (s *Session) Ended() bool {
	select {
	case <-s.exited:
		return true
	default:
		return false
	}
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
		<-s.exited
	}
}

// client answers the agent's requests.
type client struct {
	s    *Session
	host Host
	// calls are what the tool calls' updates said, by id: permission
	// requests may leave out what an earlier update told.
	mu    sync.Mutex
	calls map[acp.ToolCallId]*Permission
}

// call is what is known about a tool call.
func (c *client) call(id acp.ToolCallId) *Permission {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calls == nil {
		c.calls = map[acp.ToolCallId]*Permission{}
	}
	p := c.calls[id]
	if p == nil {
		p = &Permission{}
		c.calls[id] = p
	}
	return p
}

// learn adds what a tool call's update says to what is known of it.
func (c *client) learn(id acp.ToolCallId, title, kind string, content []acp.ToolCallContent, raw json.RawMessage) Permission {
	p := c.call(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	if title != "" {
		p.Tool = title
	}
	if kind != "" {
		p.Kind = kind
	}
	if len(raw) > 0 && string(raw) != "null" {
		p.Input = string(raw)
	}
	if content != nil {
		p.Diffs, p.Text = nil, ""
		var texts []string
		for _, tc := range content {
			switch {
			case tc.Diff != nil:
				d := Diff{Path: tc.Diff.Path, New: tc.Diff.NewText, NewFile: tc.Diff.OldText == nil}
				if tc.Diff.OldText != nil {
					d.Old = *tc.Diff.OldText
				}
				p.Diffs = append(p.Diffs, d)
			case tc.Content != nil && tc.Content.Content.Text != nil:
				texts = append(texts, tc.Content.Content.Text.Text)
			}
		}
		p.Text = strings.Join(texts, "\n")
	}
	return *p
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
	t := p.ToolCall
	title, _ := t.Title.Value()
	kind, _ := t.Kind.Value()
	content, _ := t.Content.Value()
	raw, _ := t.RawInput.Value()
	req := c.learn(t.ToolCallId, title, string(kind), content, raw)
	if req.Tool == "" {
		req.Tool = string(t.ToolCallId)
	}
	for _, o := range p.Options {
		req.Options = append(req.Options, Option{ID: string(o.OptionId), Name: o.Name, Kind: string(o.Kind)})
	}
	id, ok := c.host.Permission(ctx, req)
	if !ok {
		return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeCancelled()}, nil
	}
	return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(acp.PermissionOptionId(id))}, nil
}

func (c *client) SessionUpdate(ctx context.Context, n acp.SessionNotification) error {
	c.s.heardFrom(ctx)
	u := n.Update
	switch {
	case u.AgentMessageChunk != nil:
		if t := u.AgentMessageChunk.Content.Text; t != nil {
			c.s.events <- Text{Text: t.Text}
		}
	case u.UserMessageChunk != nil:
		if t := u.UserMessageChunk.Content.Text; t != nil {
			c.s.events <- Text{Text: t.Text, User: true}
		}
	case u.AgentThoughtChunk != nil:
		if t := u.AgentThoughtChunk.Content.Text; t != nil {
			c.s.events <- Text{Text: t.Text, Thought: true}
		}
	case u.ToolCall != nil:
		t := u.ToolCall
		c.learn(t.ToolCallId, t.Title, string(t.Kind), t.Content, t.RawInput)
		c.s.events <- ToolCall{ID: string(t.ToolCallId), Title: t.Title, Kind: string(t.Kind), Status: string(t.Status), Paths: paths(t.Locations), Output: output(t.RawOutput, nil)}
	case u.ToolCallUpdate != nil:
		t := u.ToolCallUpdate
		title, _ := t.Title.Value()
		kind, _ := t.Kind.Value()
		content, _ := t.Content.Value()
		raw, _ := t.RawInput.Value()
		c.learn(t.ToolCallId, title, string(kind), content, raw)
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
		// Content before the end describes the call; at the end, it is
		// its output.
		rawOut, _ := t.RawOutput.Value()
		if e.Status == "completed" || e.Status == "failed" {
			e.Output = output(rawOut, content)
		} else {
			e.Output = output(rawOut, nil)
		}
		c.s.events <- e
	case u.Plan != nil:
		var p Plan
		for _, e := range u.Plan.Entries {
			p.Entries = append(p.Entries, PlanEntry{Content: e.Content, Status: string(e.Status)})
		}
		c.s.events <- p
	case u.PlanUpdate != nil:
		var p Plan
		switch pc := u.PlanUpdate.Plan; {
		case pc.Items != nil:
			p.ID = string(pc.Items.PlanId)
			for _, e := range pc.Items.Entries {
				p.Entries = append(p.Entries, PlanEntry{Content: e.Content, Status: string(e.Status)})
			}
		case pc.Markdown != nil:
			p.ID, p.Markdown = string(pc.Markdown.PlanId), pc.Markdown.Content
		}
		c.s.events <- p
	case u.PlanRemoved != nil:
		c.s.events <- PlanRemoved{ID: string(u.PlanRemoved.PlanId)}
	case u.AvailableCommandsUpdate != nil:
		var cmds []Command
		for _, ac := range u.AvailableCommandsUpdate.AvailableCommands {
			cmd := Command{Name: ac.Name, Description: ac.Description}
			if ac.Input != nil && ac.Input.Unstructured != nil {
				cmd.Hint = ac.Input.Unstructured.Hint
			}
			cmds = append(cmds, cmd)
		}
		c.s.mu.Lock()
		c.s.commands = cmds
		c.s.mu.Unlock()
		c.s.events <- CommandsChanged{}
	case u.UsageUpdate != nil:
		e := Usage{Used: u.UsageUpdate.Used, Size: u.UsageUpdate.Size}
		if c := u.UsageUpdate.Cost; c != nil {
			e.Cost, e.Currency = c.Amount, c.Currency
		}
		c.s.events <- e
	case u.Notice != nil:
		e := Notice{Title: u.Notice.Title, Severity: string(u.Notice.Severity)}
		if u.Notice.Description != nil {
			e.Description = *u.Notice.Description
		}
		c.s.events <- e
	case u.ConfigOptionUpdate != nil:
		c.s.setSettings(u.ConfigOptionUpdate.ConfigOptions)
		c.s.events <- SettingsChanged{}
	case u.CurrentModeUpdate != nil:
		id := string(u.CurrentModeUpdate.CurrentModeId)
		c.s.mu.Lock()
		c.s.mode = id
		c.s.mu.Unlock()
		c.s.events <- ModeChanged{ID: id}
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

// CreateElicitation asks the user to fill in a form. hang announces
// forms only, not URLs to open.
func (c *client) CreateElicitation(ctx context.Context, r acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	if r.Form == nil {
		return acp.CreateElicitationResponse{}, acp.NewInvalidParams("hang answers forms only")
	}
	f := formOf(r.Form)
	answers, ok := c.host.Ask(ctx, f)
	if ctx.Err() != nil {
		return acp.CreateElicitationResponse{Cancel: &acp.CreateElicitationCancel{Action: "cancel"}}, nil
	}
	if !ok {
		return acp.CreateElicitationResponse{Decline: &acp.CreateElicitationDecline{Action: "decline"}}, nil
	}
	content := map[string]acp.ElicitationContentValue{}
	for k, v := range answers {
		var cv acp.ElicitationContentValue
		switch v := v.(type) {
		case string:
			s := acp.ElicitationContentValueString(v)
			cv.String = &s
		case bool:
			b := acp.ElicitationContentValueBoolean(v)
			cv.Boolean = &b
		case int64:
			i := acp.ElicitationContentValueInteger(v)
			cv.Integer = &i
		case float64:
			n := acp.ElicitationContentValueNumber(v)
			cv.Number = &n
		case []string:
			a := acp.ElicitationContentValueStringArray(v)
			cv.StringArray = &a
		default:
			continue
		}
		content[k] = cv
	}
	return acp.CreateElicitationResponse{Accept: &acp.CreateElicitationAccept{Action: "accept", Content: content}}, nil
}

// formOf reads a form's schema. Its properties come as a map, so their
// order is lost: they are sorted by key with numbers in them compared as
// numbers, which keeps question_2 before question_10.
func formOf(r *acp.CreateElicitationForm) Form {
	f := Form{Message: r.Message}
	keys := make([]string, 0, len(r.RequestedSchema.Properties))
	for k := range r.RequestedSchema.Properties {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, naturalCompare)
	val := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	options := func(os []acp.EnumOption) []Choice {
		var out []Choice
		for _, o := range os {
			out = append(out, Choice{Value: o.Const, Title: o.Title, Description: val(o.Description)})
		}
		return out
	}
	plain := func(vs []string) []Choice {
		var out []Choice
		for _, v := range vs {
			out = append(out, Choice{Value: v, Title: v})
		}
		return out
	}
	for _, k := range keys {
		p := r.RequestedSchema.Properties[k]
		fd := Field{Key: k, Required: slices.Contains(r.RequestedSchema.Required, k)}
		switch {
		case p.String != nil:
			fd.Title, fd.Description, fd.Kind = val(p.String.Title), val(p.String.Description), "text"
			if fd.Options = append(options(p.String.OneOf), plain(p.String.Enum)...); len(fd.Options) > 0 {
				fd.Kind = "choice"
			}
		case p.Array != nil:
			fd.Title, fd.Description, fd.Kind = val(p.Array.Title), val(p.Array.Description), "choices"
			switch it := p.Array.Items; {
			case it.Titled != nil:
				fd.Options = options(it.Titled.AnyOf)
			case it.String != nil:
				fd.Options = plain(it.String.Enum)
			}
		case p.Boolean != nil:
			fd.Title, fd.Description, fd.Kind = val(p.Boolean.Title), val(p.Boolean.Description), "bool"
		case p.Number != nil:
			fd.Title, fd.Description, fd.Kind = val(p.Number.Title), val(p.Number.Description), "number"
		case p.Integer != nil:
			fd.Title, fd.Description, fd.Kind = val(p.Integer.Title), val(p.Integer.Description), "integer"
		default:
			continue // a kind hang does not know
		}
		if fd.Title == "" {
			fd.Title = k
		}
		f.Fields = append(f.Fields, fd)
	}
	return f
}

// naturalCompare orders strings with runs of digits compared as numbers.
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da > 0 && db > 0 {
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if c := cmp.Compare(len(na), len(nb)); c != 0 {
				return c
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

// digits is how many digits s starts with.
func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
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

// authRequired is the error code of an agent that wants a sign-in.
const authRequired = -32000

// signInMethods are the ways an agent offered to sign in.
func signInMethods(methods []acp.AuthMethod) []SignInMethod {
	var out []SignInMethod
	for _, m := range methods {
		var sm SignInMethod
		var desc *string
		switch {
		case m.Agent != nil:
			sm = SignInMethod{ID: string(m.Agent.Id), Name: m.Agent.Name}
			desc = m.Agent.Description
		case m.Terminal != nil:
			t := m.Terminal
			sm = SignInMethod{ID: string(t.Id), Name: t.Name, Terminal: append([]string{}, t.Args...)}
			for k, v := range t.Env {
				sm.Env = append(sm.Env, k+"="+v)
			}
			sort.Strings(sm.Env)
			desc = t.Description
		default:
			continue
		}
		if desc != nil {
			sm.Description = *desc
		}
		out = append(out, sm)
	}
	return out
}
