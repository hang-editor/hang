// Package agenttest is a fake ACP agent for tests. A test binary that
// calls Main in its TestMain runs as the agent when started with
// Config's command, so tests exercise real processes and pipes.
//
// Its prompts are a script: "read PATH" reads a file through the client
// and says its first line, "write PATH TEXT" asks for permission and
// then writes TEXT through the client, "slow" works until cancelled,
// "abandon" ends with a tool call unfinished, and
// anything else is echoed back as "You said: ..." in two pieces, after a
// thought.
package agenttest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"

	"github.com/hang-editor/hang/internal/agent"
)

const envVar = "HANG_FAKE_AGENT"

// Config returns an agent config that runs the fake.
func Config() agent.Config {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return agent.Config{Name: "fake", Command: []string{exe, "-test.run=^$"}, Env: []string{envVar + "=1"}}
}

// Main runs the fake agent and exits when the environment asks for it;
// otherwise it returns at once.
func Main() {
	if os.Getenv(envVar) == "" {
		return
	}
	f := &fake{ready: make(chan struct{})}
	conn := acp.NewAgentSideConnection(f, os.Stdout, os.Stdin)
	f.conn = conn
	// The connection reads requests as soon as it exists, so a handler
	// waits for f.conn to be set before it uses it.
	close(f.ready)
	<-conn.Done()
	os.Exit(0)
}

// client is the connection to hang, once Main has set it.
func (f *fake) client() *acp.AgentSideConnection {
	<-f.ready
	return f.conn
}

type fake struct {
	model    string
	fast     bool
	mcp      []string
	mode     string
	signedIn bool
	conn     *acp.AgentSideConnection
	ready    chan struct{} // closed once conn is set
	n        int
}

func (f *fake) Initialize(ctx context.Context, p acp.InitializeRequest) (acp.InitializeResponse, error) {
	r := acp.InitializeResponse{ProtocolVersion: acp.ProtocolVersionNumber, AgentInfo: &acp.Implementation{Name: "fake-agent", Version: "1.0"}}
	r.AgentCapabilities.PromptCapabilities.EmbeddedContext = true
	r.AgentCapabilities.LoadSession = true
	r.AgentCapabilities.SessionCapabilities.List = &acp.SessionListCapabilities{}
	if os.Getenv(signedOut) != "" {
		desc := "run fake login"
		r.AuthMethods = []acp.AuthMethod{
			{Agent: &acp.AuthMethodAgent{Id: "login", Name: "Log in", Description: &desc}},
			{Terminal: &acp.AuthMethodTerminalInline{Id: "tty", Name: "In a terminal", Type: "terminal", Args: []string{"--login"}, Env: map[string]string{"FAKE_LOGIN": "1"}}},
		}
	}
	return r, nil
}

// signedOut, set, makes the fake want a sign-in before a session.
const signedOut = "HANG_FAKE_AGENT_SIGNED_OUT"

// SignedOut is Config for a fake that wants a sign-in first.
func SignedOut() agent.Config {
	c := Config()
	c.Env = append(c.Env, signedOut+"=1")
	return c
}

func (f *fake) NewSession(ctx context.Context, p acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	if os.Getenv(signedOut) != "" && !f.signedIn {
		return acp.NewSessionResponse{}, acp.NewAuthRequired(nil)
	}
	f.mcp = nil
	for _, s := range p.McpServers {
		if s.Stdio != nil {
			desc := s.Stdio.Name + ": " + s.Stdio.Command + " " + strings.Join(s.Stdio.Args, " ")
			for _, e := range s.Stdio.Env {
				desc += " " + e.Name + "=" + e.Value
			}
			f.mcp = append(f.mcp, desc)
		}
	}
	plan := "Plans without changing files"
	// Its slash commands, soon after, as real agents send them.
	go func() {
		time.Sleep(10 * time.Millisecond)
		_ = f.client().SessionUpdate(context.Background(), acp.SessionNotification{SessionId: "s1", Update: acp.SessionUpdate{AvailableCommandsUpdate: &acp.SessionAvailableCommandsUpdate{
			SessionUpdate: "available_commands_update",
			AvailableCommands: []acp.AvailableCommand{
				{Name: "review", Description: "Review the changes"},
				{Name: "explain", Description: "Explain code", Input: &acp.AvailableCommandInput{Unstructured: &acp.UnstructuredCommandInput{Hint: "what to explain"}}},
			},
		}}})
	}()
	f.model, f.fast = "standard", false
	return acp.NewSessionResponse{SessionId: "s1", ConfigOptions: f.settings(), Modes: &acp.SessionModeState{
		CurrentModeId:  "default",
		AvailableModes: []acp.SessionMode{{Id: "default", Name: "Default"}, {Id: "plan", Name: "Plan", Description: &plan}},
	}}, nil
}

func (f *fake) Prompt(ctx context.Context, p acp.PromptRequest) (acp.PromptResponse, error) {
	var text strings.Builder
	var resources []string
	for _, b := range p.Prompt {
		if b.Text != nil {
			text.WriteString(b.Text.Text)
		}
		if b.Resource != nil && b.Resource.Resource.TextResourceContents != nil {
			r := b.Resource.Resource.TextResourceContents
			resources = append(resources, r.Uri+" "+strconv.Quote(r.Text))
		}
	}
	say := func(u acp.SessionUpdate) {
		_ = f.client().SessionUpdate(ctx, acp.SessionNotification{SessionId: p.SessionId, Update: u})
	}
	fields := strings.Fields(text.String())
	f.n++
	tool := acp.ToolCallId(fmt.Sprintf("t%d", f.n))
	switch {
	case len(fields) == 1 && fields[0] == "test":
		// A command that ends with output, as a test run.
		say(acp.StartToolCall(tool, "Terminal", acp.WithStartKind(acp.ToolKindExecute), acp.WithStartStatus(acp.ToolCallStatusPending)))
		say(acp.UpdateToolCall(tool, acp.WithUpdateTitle("go test ./..."), acp.WithUpdateStatus(acp.ToolCallStatusInProgress)))
		say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusCompleted),
			acp.WithUpdateContent([]acp.ToolCallContent{acp.ToolContent(acp.TextBlock("```console\nok  \tpkg/a\t0.1s\nFAIL\tpkg/b\t0.2s\n```"))})))
		say(acp.UpdateAgentMessageText("tested"))
	case len(fields) == 1 && fields[0] == "ask":
		// Two questions as Claude Code asks them: one choice and one of
		// several, each with its own "Other" text, then the answers back.
		str := func(s string) *string { return &s }
		opt := func(v, d string) acp.EnumOption { return acp.EnumOption{Const: v, Title: v, Description: str(d)} }
		other := acp.ElicitationPropertySchema{String: &acp.ElicitationPropertySchemaString{Type: "string", Title: str("Other")}}
		res, err := f.client().CreateElicitation(ctx, acp.CreateElicitationRequest{Form: &acp.CreateElicitationForm{
			Mode: "form", Message: "Please answer the following questions.",
			Session: &acp.ElicitationSessionScope{SessionId: p.SessionId},
			RequestedSchema: acp.ElicitationSchema{Type: "object", Properties: map[string]acp.ElicitationPropertySchema{
				"question_0": {String: &acp.ElicitationPropertySchemaString{Type: "string", Title: str("Cache"), Description: str("Which cache?"),
					OneOf: []acp.EnumOption{opt("Redis", "a server"), opt("In memory", "no server")}}},
				"question_0_custom": other,
				"question_1": {Array: &acp.ElicitationPropertySchemaArray{Type: "array", Title: str("Checks"), Description: str("Which checks?"),
					Items: acp.MultiSelectItems{Titled: &acp.TitledMultiSelectItems{AnyOf: []acp.EnumOption{opt("vet", ""), opt("lint", ""), opt("test", "")}}}}},
				"question_1_custom": other,
			}},
		}})
		switch {
		case err != nil:
			say(acp.UpdateAgentMessageText("no answers: " + err.Error()))
		case res.Accept != nil:
			b, _ := json.Marshal(res.Accept.Content)
			say(acp.UpdateAgentMessageText("answers " + string(b)))
		case res.Decline != nil:
			say(acp.UpdateAgentMessageText("declined"))
		default:
			say(acp.UpdateAgentMessageText("cancelled"))
		}
	case len(fields) == 1 && fields[0] == "plans":
		// A checklist ticked off, a plan in Markdown, the checklist done.
		items := func(first acp.PlanEntryStatus) acp.SessionUpdate {
			return acp.SessionUpdate{PlanUpdate: &acp.SessionPlanUpdate{SessionUpdate: "plan_update", Plan: acp.PlanUpdateContent{Items: &acp.PlanUpdateContentItems{
				Type: "items", PlanId: "todo", Entries: []acp.PlanEntry{{Content: "read", Status: first, Priority: "medium"}, {Content: "write", Status: acp.PlanEntryStatusPending, Priority: "medium"}},
			}}}}
		}
		say(items(acp.PlanEntryStatusInProgress))
		say(items(acp.PlanEntryStatusCompleted))
		say(acp.SessionUpdate{PlanUpdate: &acp.SessionPlanUpdate{SessionUpdate: "plan_update", Plan: acp.PlanUpdateContent{Markdown: &acp.PlanUpdateContentMarkdown{Type: "markdown", PlanId: "mode", Content: "## Steps\n1. Read\n"}}}})
		say(acp.SessionUpdate{PlanRemoved: &acp.SessionUpdatePlanRemoved{SessionUpdate: "plan_removed", PlanId: "todo"}})
		say(acp.UpdateAgentMessageText("planned"))
	case len(fields) == 1 && fields[0] == "usage":
		// How much of its context the session uses, and what it cost.
		say(acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{SessionUpdate: "usage_update", Used: 1200, Size: 10000, Cost: &acp.Cost{Amount: 0.05, Currency: "USD"}}})
		desc := "the context is nearly full"
		say(acp.SessionUpdate{Notice: &acp.SessionUpdateNotice{SessionUpdate: "notice", Severity: acp.NoticeSeverityWarning, Title: "Compacting soon", Description: &desc}})
		say(acp.UpdateAgentMessageText("counted"))
	case len(fields) == 1 && fields[0] == "settings?":
		say(acp.UpdateAgentMessageText(fmt.Sprintf("model %s, fast %v", f.model, f.fast)))
	case len(fields) == 1 && fields[0] == "mcp?":
		say(acp.UpdateAgentMessageText("mcp: " + strings.Join(f.mcp, "; ")))
	case len(fields) == 1 && fields[0] == "mode?":
		say(acp.UpdateAgentMessageText("mode: " + f.mode))
	case len(fields) == 2 && fields[0] == "switch":
		// The agent changes its mode by itself.
		f.mode = fields[1]
		say(acp.SessionUpdate{CurrentModeUpdate: &acp.SessionCurrentModeUpdate{CurrentModeId: acp.SessionModeId(fields[1]), SessionUpdate: "current_mode_update"}})
		say(acp.UpdateAgentMessageText("switched"))
	case len(fields) >= 3 && fields[0] == "edit":
		// An edit made by the agent itself, as real agents mostly do.
		path := fields[1]
		say(acp.StartEditToolCall(tool, "Edit "+path, path, nil))
		if err := os.WriteFile(path, []byte(strings.Join(fields[2:], " ")+"\n"), 0o644); err != nil {
			say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusFailed)))
			break
		}
		say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusCompleted)))
		say(acp.UpdateAgentMessageText("edited " + path))
	case len(fields) >= 2 && fields[0] == "read":
		say(acp.StartReadToolCall(tool, "Read "+fields[1], fields[1]))
		r, err := f.client().ReadTextFile(ctx, acp.ReadTextFileRequest{SessionId: p.SessionId, Path: fields[1]})
		if err != nil {
			say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusFailed)))
			say(acp.UpdateAgentMessageText("could not read: " + err.Error()))
			break
		}
		say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusCompleted)))
		first, _, _ := strings.Cut(r.Content, "\n")
		say(acp.UpdateAgentMessageText("first line: " + first))
	case len(fields) >= 3 && fields[0] == "write":
		path, content := fields[1], strings.Join(fields[2:], " ")+"\n"
		say(acp.StartEditToolCall(tool, "Write "+path, path, content,
			acp.WithStartContent([]acp.ToolCallContent{acp.ToolDiffContent(path, content)})))
		perm, err := f.client().RequestPermission(ctx, acp.RequestPermissionRequest{
			SessionId: p.SessionId,
			ToolCall:  acp.ToolCallUpdate{ToolCallId: tool, Title: acp.PatchSet("Write " + path)},
			Options: []acp.PermissionOption{
				{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
				{OptionId: "reject", Name: "Reject", Kind: acp.PermissionOptionKindRejectOnce},
			},
		})
		if err != nil || perm.Outcome.Selected == nil || perm.Outcome.Selected.OptionId != "allow" {
			say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusFailed)))
			say(acp.UpdateAgentMessageText("not allowed"))
			break
		}
		if _, err := f.client().WriteTextFile(ctx, acp.WriteTextFileRequest{SessionId: p.SessionId, Path: path, Content: content}); err != nil {
			say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusFailed)))
			say(acp.UpdateAgentMessageText("write refused: " + err.Error()))
			break
		}
		say(acp.UpdateToolCall(tool, acp.WithUpdateStatus(acp.ToolCallStatusCompleted)))
		say(acp.UpdateAgentMessageText("wrote " + path))
	case len(fields) == 1 && fields[0] == "die":
		// The agent's process ends in the middle of a turn.
		say(acp.UpdateAgentMessageText("about to go"))
		fmt.Fprintln(os.Stderr, "fake agent: out of memory")
		os.Exit(3)
	case len(fields) == 1 && fields[0] == "abandon":
		// A tool call the turn ends without finishing.
		say(acp.StartToolCall(tool, "lost search", acp.WithStartKind(acp.ToolKindSearch), acp.WithStartStatus(acp.ToolCallStatusInProgress)))
		say(acp.UpdateAgentMessageText("never mind"))
	case len(fields) == 1 && fields[0] == "slow":
		say(acp.UpdateAgentMessageText("working"))
		// A command, named once it runs, as real agents do.
		say(acp.StartToolCall(tool, "Terminal", acp.WithStartKind(acp.ToolKindExecute), acp.WithStartStatus(acp.ToolCallStatusPending)))
		say(acp.UpdateToolCall(tool, acp.WithUpdateTitle("sleep forever"), acp.WithUpdateStatus(acp.ToolCallStatusInProgress)))
		<-ctx.Done()
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	default:
		say(acp.UpdateAgentThoughtText("thinking"))
		say(acp.UpdatePlan(acp.PlanEntry{Content: "answer", Status: acp.PlanEntryStatusInProgress, Priority: acp.PlanEntryPriorityMedium}))
		say(acp.UpdateAgentMessageText("You said: "))
		say(acp.UpdateAgentMessageText(text.String()))
		for _, r := range resources {
			say(acp.UpdateAgentMessageText("\nwith " + r))
		}
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func (f *fake) Cancel(ctx context.Context, p acp.CancelNotification) error { return nil }

func (f *fake) Authenticate(ctx context.Context, p acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	if p.MethodId != "login" {
		return acp.AuthenticateResponse{}, acp.NewInvalidParams(map[string]any{"method": p.MethodId})
	}
	f.signedIn = true
	return acp.AuthenticateResponse{}, nil
}
func (f *fake) Logout(ctx context.Context, p acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, nil
}
func (f *fake) CloseSession(ctx context.Context, p acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	return acp.CloseSessionResponse{}, nil
}
func (f *fake) DeleteSession(ctx context.Context, p acp.DeleteSessionRequest) (acp.DeleteSessionResponse, error) {
	return acp.DeleteSessionResponse{}, nil
}
func (f *fake) ListSessions(ctx context.Context, p acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	// Two earlier sessions, the older first, and the one open now.
	older, newer := "Older work", "Fixing the parser"
	t1, t2 := "2026-12-01T10:00:00Z", "2026-12-20T10:00:00Z"
	return acp.ListSessionsResponse{Sessions: []acp.SessionInfo{
		{SessionId: "old1", Cwd: *p.Cwd, Title: &older, UpdatedAt: &t1},
		{SessionId: "s1", Cwd: *p.Cwd},
		{SessionId: "old2", Cwd: *p.Cwd, Title: &newer, UpdatedAt: &t2},
	}}, nil
}

// LoadSession tells an earlier session's conversation again.
func (f *fake) LoadSession(ctx context.Context, p acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	if p.SessionId != "old1" && p.SessionId != "old2" {
		return acp.LoadSessionResponse{}, acp.NewInvalidParams(map[string]any{"sessionId": p.SessionId})
	}
	say := func(u acp.SessionUpdate) {
		_ = f.client().SessionUpdate(ctx, acp.SessionNotification{SessionId: p.SessionId, Update: u})
	}
	say(acp.UpdateUserMessageText("why does the parser fail?"))
	say(acp.UpdateAgentMessageText("It skips the last token."))
	return acp.LoadSessionResponse{}, nil
}
func (f *fake) ResumeSession(ctx context.Context, p acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, nil
}
func (f *fake) SetSessionConfigOption(ctx context.Context, p acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	switch {
	case p.ValueId != nil && p.ValueId.ConfigId == "model" && (p.ValueId.Value == "standard" || p.ValueId.Value == "large"):
		f.model = string(p.ValueId.Value)
	case p.Boolean != nil && p.Boolean.ConfigId == "fast":
		f.fast = p.Boolean.Value
	default:
		return acp.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(map[string]any{"setting": "unknown"})
	}
	return acp.SetSessionConfigOptionResponse{ConfigOptions: f.settings()}, nil
}

// settings are the fake's session settings: a model to choose and fast
// on or off.
func (f *fake) settings() []acp.SessionConfigOption {
	big := "Slower, better"
	model := acp.SessionConfigOptionCategory("model")
	choices := acp.SessionConfigSelectOptionsUngrouped{{Value: "standard", Name: "Standard"}, {Value: "large", Name: "Large", Description: &big}}
	return []acp.SessionConfigOption{
		{Select: &acp.SessionConfigOptionSelect{Id: "model", Name: "Model", Category: &model, Type: "select", CurrentValue: acp.SessionConfigValueId(f.model), Options: acp.SessionConfigSelectOptions{Ungrouped: &choices}}},
		{Boolean: &acp.SessionConfigOptionBoolean{Id: "fast", Name: "Fast", Type: "boolean", CurrentValue: f.fast}},
	}
}
func (f *fake) SetSessionMode(ctx context.Context, p acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	if p.ModeId != "default" && p.ModeId != "plan" {
		return acp.SetSessionModeResponse{}, acp.NewInvalidParams(map[string]any{"mode": p.ModeId})
	}
	f.mode = string(p.ModeId)
	return acp.SetSessionModeResponse{}, nil
}
