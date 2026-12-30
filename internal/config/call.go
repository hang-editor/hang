package config

import (
	"fmt"
	"sort"
	"strings"

	rt "code.knabel.dev/zirric-lang/zirric/pkg/runtime"
	"code.knabel.dev/zirric-lang/zirric/pkg/vm"

	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
)

// Snapshot is the editor state a plugin call reads. It is a copy: the
// editor goes on while a slow plugin runs.
type Snapshot struct {
	Text      text.Rope
	Selection text.Selection
	Mode      string
	Count     int
	HasCount  bool
	Register  string
	Path      string
	// Answer is passed as the second argument when set: a Spawn's
	// *Output, a Request's *Response or a ClientCommand's Arguments.
	Answer any
	// Filled are what hang asked for the command's NextKey and Prompt
	// fields, by field.
	Filled map[int]string
}

// Arguments are a server command's arguments, decoded from JSON.
type Arguments []any

// Request sends an HTTP request; Done gets the response.
type Request struct {
	Method, URL, Body string
	Headers           map[string]string
	Done              *Plugin
}

// Response is the answer to a Request.
type Response struct {
	Status      int
	Headers     map[string]string
	Body, Error string
}

// Output is what a spawned program printed.
type Output struct {
	Code           int
	Stdout, Stderr string
}

// Spawn runs a program, in Dir when set and with Env added to hang's
// environment; Done gets its output.
type Spawn struct {
	Command []string
	Input   string
	Dir     string
	Env     []string
	Done    *Plugin
}

// Effect is something a plugin asked for, converted to Go.
type Effect any

// Edit replaces parts of the document; the edits are sorted and do not
// overlap.
type Edit struct{ Edits []text.Edit }

// Select replaces the selection; the first range is the primary one.
type Select struct{ Ranges []text.Range }

// Notify shows a message.
type Notify struct{ Message string }

// Run runs a command with its arguments; Plugin, for a command of the
// config's own, carries it out instead.
type Run struct {
	Command string
	Args    []string
	Plugin  *Plugin
}

// Panel shows text in a pane of its own.
type Panel struct{ Title, Text string }

// StyledPanel shows lines in colors in a pane of its own; enter on one
// runs its function.
type StyledPanel struct {
	Title string
	Lines []StyledLine
}

// StyledLine is a line of a StyledPanel.
type StyledLine struct {
	Pieces []Piece
	Run    *Plugin
}

// Piece is part of a StyledLine, in a syntax class's color.
type Piece struct {
	Text  string
	Class syntax.Class
}

// Debug starts debugging with the debugger of that name, or the shown
// file's for "", launched with Launch in place of its own arguments.
type Debug struct {
	Debugger string
	Launch   map[string]any
}

// Enter enters a mode.
type Enter struct{ Mode string }

// Pick opens a picker of choices; a depth above 0 makes a tree.
type Pick struct {
	Title   string
	Choices []Choice
}

// Choice is an entry of a Pick; choosing it calls Run. A hang.Branch
// has Children, called for the entries below it when it is opened.
type Choice struct {
	Label    string
	Depth    int
	Run      *Plugin
	Children *Plugin
}

// Choices is the answer of a branch's children.
type Choices struct {
	Choices []Choice
	Err     error
}

// Children calls a branch's children function on the host's goroutine,
// as Call does.
func (h *Host) Children(p *Plugin, s Snapshot) <-chan Choices {
	ch := make(chan Choices, 1)
	h.calls <- func() {
		choices, err := h.children(p, s)
		if err != nil {
			err = fmt.Errorf("%s: %w", p.Name, err)
		}
		ch <- Choices{Choices: choices, Err: err}
	}
	return ch
}

func (h *Host) children(p *Plugin, s Snapshot) ([]Choice, error) {
	ctx, err := h.context(s)
	if err != nil {
		return nil, err
	}
	answer, err := callSafely(h.m, p.fn, ctx)
	if err != nil {
		return nil, err
	}
	list, ok := answer.(rt.Array)
	if !ok {
		return nil, fmt.Errorf("children returned a %s, not a list of hang.Choice", rt.TypeName(answer))
	}
	return convertChoices(list)
}

// convertChoices reads a list of hang.Choice and hang.Branch.
func convertStyledPanel(e rt.RuntimeValue) (StyledPanel, error) {
	p := StyledPanel{Title: str(e.Lookup("title"))}
	lines, ok := e.Lookup("lines").(rt.Array)
	if !ok {
		return p, fmt.Errorf("lines is not a list")
	}
	for j, l := range lines {
		if kind := rt.TypeName(l); kind != "Line" {
			return p, fmt.Errorf("line %d is a %s, not a hang.Line", j+1, kind)
		}
		pieces, ok := l.Lookup("pieces").(rt.Array)
		if !ok {
			return p, fmt.Errorf("line %d: pieces is not a list", j+1)
		}
		line := StyledLine{Run: &Plugin{fn: l.Lookup("run"), Name: p.Title + " line"}}
		for k, pc := range pieces {
			if kind := rt.TypeName(pc); kind != "Piece" {
				return p, fmt.Errorf("line %d, piece %d is a %s, not a hang.Piece", j+1, k+1, kind)
			}
			style := str(pc.Lookup("style"))
			class, ok := syntax.ClassNamed(style)
			if !ok {
				return p, fmt.Errorf("line %d, piece %d: there is no style %q; styles are %s, or \"\"",
					j+1, k+1, style, strings.Join(syntax.ClassNames(), ", "))
			}
			text := strings.ReplaceAll(str(pc.Lookup("text")), "\n", " ")
			line.Pieces = append(line.Pieces, Piece{Text: text, Class: class})
		}
		p.Lines = append(p.Lines, line)
	}
	return p, nil
}

func convertChoices(list rt.Array) ([]Choice, error) {
	var out []Choice
	for j, c := range list {
		kind := rt.TypeName(c)
		if kind != "Choice" && kind != "Branch" {
			return nil, fmt.Errorf("choice %d is a %s, not a hang.Choice", j, kind)
		}
		depth, err := toInt(c.Lookup("depth"), "depth")
		if err != nil {
			return nil, fmt.Errorf("choice %d: %w", j, err)
		}
		label := str(c.Lookup("label"))
		choice := Choice{Label: label, Depth: max(depth, 0), Run: &Plugin{fn: c.Lookup("run"), Name: label}}
		if kind == "Branch" {
			choice.Children = &Plugin{fn: c.Lookup("children"), Name: label + " children"}
		}
		out = append(out, choice)
	}
	return out, nil
}

// Result is what a plugin call answered.
type Result struct {
	Effects []Effect
	Err     error
}

// Call runs a plugin on the host's goroutine. The answer arrives on the
// returned channel. Call does not wait for the plugin; it waits only if the
// previous call is still queued, so callers make one call at a time.
func (h *Host) Call(p *Plugin, s Snapshot) <-chan Result {
	ch := make(chan Result, 1)
	h.calls <- func() {
		effects, err := h.call(p, s)
		if err != nil {
			err = fmt.Errorf("%s: %w", p.Name, err)
		}
		ch <- Result{Effects: effects, Err: err}
	}
	return ch
}

func (h *Host) call(p *Plugin, s Snapshot) ([]Effect, error) {
	ctx, err := h.context(s)
	if err != nil {
		return nil, err
	}
	args := []rt.RuntimeValue{ctx}
	if p.self != nil {
		args = append(args, filled(p, s))
	}
	if s.Answer != nil {
		var out rt.RuntimeValue
		var err error
		switch a := s.Answer.(type) {
		case *Output:
			out, err = rt.MakeDataValueNamed(h.m, "hang", "Output", map[string]rt.RuntimeValue{
				"code": rt.Int(a.Code), "stdout": rt.String(a.Stdout), "stderr": rt.String(a.Stderr),
			})
		case Arguments:
			out, err = toZirric([]any(a))
			if err == nil && out == nil {
				out = rt.Array{}
			}
		case *Response:
			headers := rt.Dict{}
			for k, v := range a.Headers {
				headers[rt.String(k)] = rt.String(v)
			}
			out, err = rt.MakeDataValueNamed(h.m, "hang", "Response", map[string]rt.RuntimeValue{
				"status": rt.Int(a.Status), "headers": headers, "body": rt.String(a.Body), "error": rt.String(a.Error),
			})
		}
		if err != nil {
			return nil, err
		}
		args = append(args, out)
	}
	answer, err := callSafely(h.m, p.fn, args...)
	if err != nil {
		return nil, err
	}
	return convertEffects(h.m, answer)
}

func (h *Host) context(s Snapshot) (rt.RuntimeValue, error) {
	span := func(r text.Range) (rt.RuntimeValue, error) {
		return rt.MakeDataValueNamed(h.m, "hang", "Span", map[string]rt.RuntimeValue{
			"anchor": rt.Int(r.Anchor), "head": rt.Int(r.Head),
		})
	}
	selections := rt.MakeNativeFunc("selections", 0, func(_ rt.VMCaller, _ []rt.RuntimeValue) (rt.RuntimeValue, error) {
		out := make(rt.Array, 0, len(s.Selection.Ranges))
		for _, r := range s.Selection.Ranges {
			v, err := span(r)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	})
	textOf := rt.MakeNativeFunc("text", 1, func(_ rt.VMCaller, args []rt.RuntimeValue) (rt.RuntimeValue, error) {
		r, err := toRange(args[0], s.Text.Len())
		if err != nil {
			return nil, err
		}
		return rt.String(s.Text.Slice(r.From(), r.To())), nil
	})
	return rt.MakeDataValueNamed(h.m, "hang", "Context", map[string]rt.RuntimeValue{
		"selections": selections,
		"text":       textOf,
		"mode":       rt.String(s.Mode),
		"count":      rt.Int(s.Count),
		"register":   rt.String(s.Register),
		"path":       rt.String(s.Path),
		"primary":    rt.Int(s.Selection.Primary),
		"hasCount":   rt.Bool(s.HasCount),
	})
}

func toInt(v rt.RuntimeValue, what string) (int, error) {
	n, ok := v.(rt.Int)
	if !ok {
		return 0, fmt.Errorf("%s is a %s, not an Int", what, rt.TypeName(v))
	}
	return int(n), nil
}

func toRange(v rt.RuntimeValue, docLen int) (text.Range, error) {
	if rt.TypeName(v) != "Span" {
		return text.Range{}, fmt.Errorf("expected a hang.Span, got %s", rt.TypeName(v))
	}
	a, err := toInt(v.Lookup("anchor"), "anchor")
	if err != nil {
		return text.Range{}, err
	}
	h, err := toInt(v.Lookup("head"), "head")
	if err != nil {
		return text.Range{}, err
	}
	// docLen < 0 leaves the check to whoever applies the span later.
	if a < 0 || h < 0 || (docLen >= 0 && (a > docLen || h > docLen)) {
		return text.Range{}, fmt.Errorf("span %d..%d is outside the document (0..%d)", a, h, docLen)
	}
	return text.Range{Anchor: a, Head: h}, nil
}

// convertEffects checks the shape of effects. Positions are checked when
// they are applied, since an earlier Edit can change the document length.
func convertEffects(m *vm.VM, v rt.RuntimeValue) ([]Effect, error) {
	list, ok := v.(rt.Array)
	if !ok {
		return nil, fmt.Errorf("answered %s, not a list of hang.Effect", rt.TypeName(v))
	}
	var out []Effect
	for i, e := range list {
		switch rt.TypeName(e) {
		case "Edit":
			changes, ok := e.Lookup("changes").(rt.Array)
			if !ok {
				return nil, fmt.Errorf("effect %d: changes is not a list", i)
			}
			edits := make([]text.Edit, 0, len(changes))
			for _, c := range changes {
				from, err := toInt(c.Lookup("from"), "from")
				if err != nil {
					return nil, err
				}
				to, err := toInt(c.Lookup("to"), "to")
				if err != nil {
					return nil, err
				}
				if from < 0 || from > to {
					return nil, fmt.Errorf("effect %d: change %d..%d runs backwards", i, from, to)
				}
				edits = append(edits, text.Edit{From: from, To: to, Text: str(c.Lookup("text"))})
			}
			sort.SliceStable(edits, func(a, b int) bool { return edits[a].From < edits[b].From })
			for j := 1; j < len(edits); j++ {
				if edits[j].From < edits[j-1].To {
					return nil, fmt.Errorf("effect %d: changes overlap at %d", i, edits[j].From)
				}
			}
			out = append(out, Edit{Edits: edits})
		case "Select":
			spans, ok := e.Lookup("spans").(rt.Array)
			if !ok || len(spans) == 0 {
				return nil, fmt.Errorf("effect %d: Select needs at least one span", i)
			}
			var ranges []text.Range
			for _, sp := range spans {
				r, err := toRange(sp, -1)
				if err != nil {
					return nil, fmt.Errorf("effect %d: %w", i, err)
				}
				ranges = append(ranges, r)
			}
			out = append(out, Select{Ranges: ranges})
		case "Notify":
			out = append(out, Notify{Message: str(e.Lookup("message"))})
		case "Run":
			cmd := e.Lookup("command")
			name, args, err := commandOf(m, cmd)
			if err != nil {
				return nil, fmt.Errorf("effect %d: %w", i, err)
			}
			p, err := runEffectsOf(m, cmd, name)
			if err != nil {
				return nil, fmt.Errorf("effect %d: %w", i, err)
			}
			out = append(out, Run{Command: name, Args: args, Plugin: p})
		case "Spawn", "SpawnInDir":
			list, ok := e.Lookup("command").(rt.Array)
			if !ok || len(list) == 0 {
				return nil, fmt.Errorf("effect %d: command is not a list with the program first", i)
			}
			spawn := Spawn{Input: str(e.Lookup("input")), Done: &Plugin{fn: e.Lookup("done"), Name: "spawn"}}
			for _, a := range list {
				s, ok := a.(rt.String)
				if !ok {
					return nil, fmt.Errorf("effect %d: command lists a %s, not a String", i, rt.TypeName(a))
				}
				spawn.Command = append(spawn.Command, string(s))
			}
			if rt.TypeName(e) == "SpawnInDir" {
				spawn.Dir = str(e.Lookup("dir"))
				env, ok := e.Lookup("env").(rt.Dict)
				if !ok {
					return nil, fmt.Errorf("effect %d: env is not a dict", i)
				}
				for k, v := range env {
					ks, ok1 := k.(rt.String)
					vs, ok2 := v.(rt.String)
					if !ok1 || !ok2 {
						return nil, fmt.Errorf("effect %d: env must map strings to strings", i)
					}
					spawn.Env = append(spawn.Env, string(ks)+"="+string(vs))
				}
				sort.Strings(spawn.Env)
			}
			spawn.Done.Name = "spawn " + spawn.Command[0]
			out = append(out, spawn)
		case "Request":
			req := Request{Method: str(e.Lookup("method")), URL: str(e.Lookup("url")), Body: str(e.Lookup("body")),
				Done: &Plugin{fn: e.Lookup("done"), Name: "request"}}
			if req.Method == "" {
				req.Method = "GET"
			}
			headers, ok := e.Lookup("headers").(rt.Dict)
			if !ok {
				return nil, fmt.Errorf("effect %d: headers is not a dict", i)
			}
			for k, v := range headers {
				ks, ok1 := k.(rt.String)
				vs, ok2 := v.(rt.String)
				if !ok1 || !ok2 {
					return nil, fmt.Errorf("effect %d: headers must map strings to strings", i)
				}
				if req.Headers == nil {
					req.Headers = map[string]string{}
				}
				req.Headers[string(ks)] = string(vs)
			}
			req.Done.Name = "request " + req.URL
			out = append(out, req)
		case "Panel":
			out = append(out, Panel{Title: str(e.Lookup("title")), Text: str(e.Lookup("text"))})
		case "StyledPanel":
			p, err := convertStyledPanel(e)
			if err != nil {
				return nil, fmt.Errorf("effect %d: %w", i, err)
			}
			out = append(out, p)
		case "Enter":
			out = append(out, Enter{Mode: str(e.Lookup("mode"))})
		case "Debug":
			launch, err := fromZirric(e.Lookup("launch"))
			if err != nil {
				return nil, fmt.Errorf("effect %d: launch: %w", i, err)
			}
			args, ok := launch.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("effect %d: launch is a %s, not a Dict", i, rt.TypeName(e.Lookup("launch")))
			}
			out = append(out, Debug{Debugger: str(e.Lookup("debugger")), Launch: args})
		case "Pick":
			choices, ok := e.Lookup("choices").(rt.Array)
			if !ok {
				return nil, fmt.Errorf("effect %d: choices is not a list", i)
			}
			list, err := convertChoices(choices)
			if err != nil {
				return nil, fmt.Errorf("effect %d: %w", i, err)
			}
			out = append(out, Pick{Title: str(e.Lookup("title")), Choices: list})
		default:
			return nil, fmt.Errorf("effect %d is a %s, not a hang.Effect", i, rt.TypeName(e))
		}
	}
	return out, nil
}

// filled is the command value p carries out, with the fields hang fills
// in that are not given filled from s.
func filled(p *Plugin, s Snapshot) rt.RuntimeValue {
	dv, ok := p.self.(*rt.DataValue)
	if !ok || len(p.Fills) == 0 {
		return p.self
	}
	cp := *dv
	cp.Values = append([]rt.RuntimeValue(nil), dv.Values...)
	for _, f := range p.Fills {
		if p.Given(f.Field) {
			continue
		}
		switch f.Kind {
		case "Count":
			cp.Values[f.Field] = rt.Int(s.Count)
		case "Register":
			cp.Values[f.Field] = rt.String(s.Register)
		case "Selection":
			r := s.Selection.PrimaryRange()
			cp.Values[f.Field] = rt.String(s.Text.Slice(r.From(), r.To()))
		default:
			cp.Values[f.Field] = rt.String(s.Filled[f.Field])
		}
	}
	return &cp
}
