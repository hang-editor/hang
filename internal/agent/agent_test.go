package agent_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/agent/agenttest"
)

func TestMain(m *testing.M) {
	agenttest.Main() // the test binary doubles as a fake agent
	os.Exit(m.Run())
}

// host keeps files in memory and answers permissions as told.
type host struct {
	mu     sync.Mutex
	files  map[string]string
	allow  bool
	refuse error
	asked  agent.Permission
	// form is the form asked, answered with answers.
	form    agent.Form
	answers map[string]any
}

func (h *host) Ask(ctx context.Context, f agent.Form) (map[string]any, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.form = f
	return h.answers, h.answers != nil
}

func (h *host) ReadFile(path string, line, limit int) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.files[path]
	if !ok {
		return "", errors.New("no such file")
	}
	return t, nil
}

func (h *host) WriteFile(ctx context.Context, path, text string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.refuse != nil {
		return h.refuse
	}
	h.files[path] = text
	return nil
}

func (h *host) Permission(ctx context.Context, p agent.Permission) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = p
	if !h.allow {
		return "reject", true
	}
	return "allow", true
}

// prompt sends text and collects the events up to Done.
func prompt(t *testing.T, s *agent.Session, text string) ([]agent.Event, agent.Done) {
	t.Helper()
	if err := s.Prompt(text); err != nil {
		t.Fatal(err)
	}
	var events []agent.Event
	timeout := time.After(10 * time.Second)
	for {
		select {
		case e := <-s.Events():
			if d, ok := e.(agent.Done); ok {
				return events, d
			}
			events = append(events, e)
		case <-timeout:
			t.Fatalf("no end of %q; events %v", text, events)
		}
	}
}

func messages(events []agent.Event) string {
	var sb strings.Builder
	for _, e := range events {
		if t, ok := e.(agent.Text); ok && !t.Thought {
			sb.WriteString(t.Text)
		}
	}
	return sb.String()
}

func TestSession(t *testing.T) {
	h := &host{files: map[string]string{"/w/a.txt": "alpha\nbeta\n"}}
	s, err := agent.Start(context.Background(), agenttest.Config(), t.TempDir(), h)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Agent != "fake-agent 1.0" {
		t.Errorf("agent %q", s.Agent)
	}

	// Replies stream in pieces, with thoughts and a plan.
	events, done := prompt(t, s, "hello there")
	if done.Err != nil || done.Reason != "end_turn" {
		t.Errorf("done %+v", done)
	}
	if got := messages(events); got != "You said: hello there" {
		t.Errorf("message %q", got)
	}
	var thought, plan bool
	for _, e := range events {
		switch e := e.(type) {
		case agent.Text:
			thought = thought || e.Thought && e.Text == "thinking"
		case agent.Plan:
			plan = len(e.Entries) == 1 && e.Entries[0].Content == "answer" && e.Entries[0].Status == "in_progress"
		}
	}
	if !thought || !plan {
		t.Errorf("thought %v, plan %v: %v", thought, plan, events)
	}

	// The agent reads through the host, with a tool call around it.
	events, _ = prompt(t, s, "read /w/a.txt")
	if got := messages(events); got != "first line: alpha" {
		t.Errorf("read: %q", got)
	}
	var statuses []string
	for _, e := range events {
		if c, ok := e.(agent.ToolCall); ok {
			statuses = append(statuses, c.Status)
			if c.Title != "" && c.Title != "Read /w/a.txt" {
				t.Errorf("tool title %q", c.Title)
			}
		}
	}
	if strings.Join(statuses, " ") != "pending completed" {
		t.Errorf("tool statuses %q", statuses)
	}

	// Writing asks for permission; rejected, nothing is written.
	events, _ = prompt(t, s, "write /w/b.txt new text")
	if got := messages(events); got != "not allowed" || h.files["/w/b.txt"] != "" || len(h.asked.Options) != 2 || h.asked.Options[0].Kind != "allow_once" {
		t.Errorf("rejected: %q, %q, %+v", got, h.files["/w/b.txt"], h.asked)
	}
	// The request carries the edit: the start of the call had the diff.
	if a := h.asked; a.Tool != "Write /w/b.txt" || a.Kind != "edit" || len(a.Diffs) != 1 || a.Diffs[0].Path != "/w/b.txt" || a.Diffs[0].New != "new text\n" {
		t.Errorf("request %+v", a)
	}
	h.allow = true
	events, _ = prompt(t, s, "write /w/b.txt new text")
	if got := messages(events); got != "wrote /w/b.txt" || h.files["/w/b.txt"] != "new text\n" {
		t.Errorf("allowed: %q, %q", got, h.files["/w/b.txt"])
	}
	// The host may refuse the write, as when the user rejects the change.
	h.refuse = errors.New("the user rejected the change")
	events, _ = prompt(t, s, "write /w/c.txt more")
	if got := messages(events); !strings.Contains(got, "write refused") || !strings.Contains(got, "rejected the change") {
		t.Errorf("refused: %q", got)
	}

	// One prompt at a time; cancelling ends the running one.
	if err := s.Prompt("slow"); err != nil {
		t.Fatal(err)
	}
	if err := s.Prompt("again"); err == nil {
		t.Error("a second prompt while one runs")
	}
	// It runs a command, named once it runs.
	for e := range s.Events() {
		if tc, ok := e.(agent.ToolCall); ok && tc.Title == "sleep forever" && tc.Status == "in_progress" {
			break
		}
	}
	s.Cancel()
	select {
	case e := <-s.Events():
		if d, ok := e.(agent.Done); !ok || d.Reason != "cancelled" {
			t.Errorf("after cancel: %#v", e)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancel did not end the prompt")
	}
}

func TestModes(t *testing.T) {
	s, err := agent.Start(context.Background(), agenttest.Config(), t.TempDir(), &host{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	modes, current := s.Modes()
	if len(modes) != 2 || current != "default" || modes[1].Name != "Plan" || modes[1].Description == "" {
		t.Fatalf("modes %+v, current %q", modes, current)
	}
	if err := s.SetMode(context.Background(), "nope"); err == nil {
		t.Error("an unknown mode was taken")
	}
	if err := s.SetMode(context.Background(), "plan"); err != nil {
		t.Fatal(err)
	}
	if _, current := s.Modes(); current != "plan" {
		t.Errorf("current %q", current)
	}
	if err := s.Prompt("switch default"); err != nil {
		t.Fatal(err)
	}
	var changed bool
	for e := range s.Events() {
		if c, ok := e.(agent.ModeChanged); ok && c.ID == "default" {
			changed = true
		}
		if _, ok := e.(agent.Done); ok {
			break
		}
	}
	if _, current := s.Modes(); !changed || current != "default" {
		t.Errorf("the agent's own change: %v, %q", changed, current)
	}
}

func TestSignIn(t *testing.T) {
	s, err := agent.Start(context.Background(), agenttest.SignedOut(), t.TempDir(), &host{})
	var need *agent.SignInNeeded
	if !errors.As(err, &need) || s == nil {
		t.Fatalf("err %v", err)
	}
	defer s.Close()
	if err.Error() != "fake wants you to sign in first: Log in (run fake login); In a terminal" || need.Methods[1].Terminal[0] != "--login" || need.Methods[1].Env[0] != "FAKE_LOGIN=1" {
		t.Errorf("err %v, %+v", err, need.Methods)
	}
	if err := s.SignIn(context.Background(), "nope"); err == nil {
		t.Errorf("an unknown method signed in")
	}
	if err := s.SignIn(context.Background(), "login"); err != nil {
		t.Fatal(err)
	}
	if err := s.Prompt("hi"); err != nil {
		t.Fatal(err)
	}
	for e := range s.Events() {
		if d, ok := e.(agent.Done); ok {
			if d.Err != nil {
				t.Error(d.Err)
			}
			break
		}
	}
}

func TestStartFails(t *testing.T) {
	cfg := agent.Config{Name: "broken", Command: []string{"sh", "-c", "echo not signed in >&2; exit 3"}}
	_, err := agent.Start(context.Background(), cfg, t.TempDir(), &host{})
	if err == nil || !strings.Contains(err.Error(), "broken stopped (exit status 3) while starting") || !strings.Contains(err.Error(), "not signed in") {
		t.Errorf("err %v", err)
	}
}

func TestPastSessions(t *testing.T) {
	s, err := agent.Start(context.Background(), agenttest.Config(), t.TempDir(), &host{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	past, err := s.Past(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(past) != 2 || past[0].ID != "old2" || past[0].Title != "Fixing the parser" || past[1].ID != "old1" || past[0].Updated.IsZero() {
		t.Fatalf("past %+v", past)
	}
	if err := s.Load(context.Background(), "nope"); err == nil {
		t.Error("an unknown session loaded")
	}
	if err := s.Load(context.Background(), "old2"); err != nil {
		t.Fatal(err)
	}
	// The conversation came again, what the user said marked.
	var user, reply bool
	for len(s.Events()) > 0 || !(user && reply) {
		e := <-s.Events()
		if tx, ok := e.(agent.Text); ok {
			user = user || tx.User && tx.Text == "why does the parser fail?"
			reply = reply || !tx.User && tx.Text == "It skips the last token."
		}
	}
}

func TestAsk(t *testing.T) {
	h := &host{answers: map[string]any{"question_0": "Redis", "question_1": []string{"vet", "test"}}}
	s, err := agent.Start(context.Background(), agenttest.Config(), t.TempDir(), h)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	evs, _ := prompt(t, s, "ask")
	if got := messages(evs); got != `answers {"question_0":"Redis","question_1":["vet","test"]}` {
		t.Errorf("reply %q", got)
	}
	h.mu.Lock()
	f := h.form
	h.mu.Unlock()
	var kinds []string
	for _, fd := range f.Fields {
		kinds = append(kinds, fd.Key+":"+fd.Kind+":"+fd.Title)
	}
	if got := strings.Join(kinds, " "); got != "question_0:choice:Cache question_0_custom:text:Other question_1:choices:Checks question_1_custom:text:Other" {
		t.Errorf("fields %s", got)
	}
	if o := f.Fields[0].Options; len(o) != 2 || o[1].Value != "In memory" || o[1].Description != "no server" {
		t.Errorf("options %+v", o)
	}
	h.mu.Lock()
	h.answers = nil
	h.mu.Unlock()
	if evs, _ := prompt(t, s, "ask"); messages(evs) != "declined" {
		t.Errorf("declined: %q", messages(evs))
	}
}

func TestNaturalOrder(t *testing.T) {
	keys := []string{"question_10", "question_2", "question_2_custom", "a", "question_1"}
	slices.SortFunc(keys, agent.NaturalCompare)
	if got := strings.Join(keys, " "); got != "a question_1 question_2 question_2_custom question_10" {
		t.Errorf("order %s", got)
	}
}

// An agent whose process ends in the middle of a turn: what it said
// before arrives before the turn's end, though the connection fails the
// prompt as soon as it closes and handles the notifications it read
// after that.
func TestCrashKeepsLastWords(t *testing.T) {
	for i := 0; i < 20; i++ {
		s, err := agent.Start(context.Background(), agenttest.Config(), t.TempDir(), &host{})
		if err != nil {
			t.Fatal(err)
		}
		events, done := prompt(t, s, "die")
		s.Close()
		if done.Err == nil {
			t.Fatalf("done %+v", done)
		}
		if got := messages(events); got != "about to go" {
			t.Fatalf("run %d: before the end of the turn, %q", i, got)
		}
	}
}
