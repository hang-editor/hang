package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"typefox.dev/lsp"
)

// Requests that change the workspace.
const (
	Rename         = "textDocument/rename"
	CodeAction     = "textDocument/codeAction"
	ExecuteCommand = "workspace/executeCommand"
)

// WorkspaceEdit is a list of changes to documents and files, in order.
type WorkspaceEdit struct{ Changes []DocumentChange }

// DocumentChange edits a document or creates, renames or deletes a file.
type DocumentChange struct {
	// Kind is "" for text edits, else "create", "rename" or "delete".
	Kind string
	URI  string
	// Version is the document version the edits are for, if the server
	// says.
	Version *int32
	Edits   []lsp.TextEdit
	// NewURI is where "rename" moves URI to.
	NewURI                               string
	Overwrite, IgnoreIfExists, Recursive bool
}

// ApplyEdit is a server's request to change the workspace; the program
// answers on Reply with nil once applied, or why it was not.
type ApplyEdit struct {
	Client *Client
	Label  string
	Edit   WorkspaceEdit
	Reply  chan<- error
}

// ParseWorkspaceEdit reads a WorkspaceEdit: documentChanges when given,
// else changes.
func ParseWorkspaceEdit(raw json.RawMessage) (WorkspaceEdit, error) {
	var we struct {
		Changes         map[string][]lsp.TextEdit `json:"changes"`
		DocumentChanges []json.RawMessage         `json:"documentChanges"`
	}
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return WorkspaceEdit{}, nil
	}
	if err := json.Unmarshal(raw, &we); err != nil {
		return WorkspaceEdit{}, err
	}
	var out WorkspaceEdit
	if we.DocumentChanges != nil {
		for _, dc := range we.DocumentChanges {
			var c struct {
				Kind         string `json:"kind"`
				URI          string `json:"uri"`
				OldURI       string `json:"oldUri"`
				NewURI       string `json:"newUri"`
				TextDocument *struct {
					URI     string `json:"uri"`
					Version *int32 `json:"version"`
				} `json:"textDocument"`
				Edits   []lsp.TextEdit `json:"edits"` // annotated edits read as plain ones
				Options struct {
					Overwrite      bool `json:"overwrite"`
					IgnoreIfExists bool `json:"ignoreIfExists"`
					Recursive      bool `json:"recursive"`
				} `json:"options"`
			}
			if err := json.Unmarshal(dc, &c); err != nil {
				return WorkspaceEdit{}, err
			}
			ch := DocumentChange{Kind: c.Kind, URI: c.URI, Overwrite: c.Options.Overwrite,
				IgnoreIfExists: c.Options.IgnoreIfExists, Recursive: c.Options.Recursive}
			switch c.Kind {
			case "":
				if c.TextDocument == nil {
					return WorkspaceEdit{}, fmt.Errorf("a document change without a document")
				}
				ch.URI, ch.Version, ch.Edits = c.TextDocument.URI, c.TextDocument.Version, c.Edits
			case "rename":
				ch.URI, ch.NewURI = c.OldURI, c.NewURI
			case "create", "delete":
			default:
				return WorkspaceEdit{}, fmt.Errorf("unknown document change %q", c.Kind)
			}
			out.Changes = append(out.Changes, ch)
		}
		return out, nil
	}
	uris := make([]string, 0, len(we.Changes))
	for u := range we.Changes {
		uris = append(uris, u)
	}
	sort.Strings(uris)
	for _, u := range uris {
		out.Changes = append(out.Changes, DocumentChange{URI: u, Edits: we.Changes[u]})
	}
	return out, nil
}

// PrepareRename returns the range and current name of the symbol at pos;
// ok is false when the server says it cannot be renamed. When the server
// does not prepare renames, the range is empty and ok is true.
func (c *Client) PrepareRename(ctx context.Context, uri string, pos lsp.Position) (rng *lsp.Range, placeholder string, ok bool, err error) {
	if p := c.Caps.RenameProvider; p == nil || !p.PrepareProvider {
		return nil, "", true, nil
	}
	var raw json.RawMessage
	if err := c.Call(ctx, "textDocument/prepareRename", &lsp.PrepareRenameParams{TextDocumentPositionParams: positionParams(uri, pos)}, &raw); err != nil {
		return nil, "", false, err
	}
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, "", false, nil
	}
	// Range | {range, placeholder} | {defaultBehavior}
	var res struct {
		lsp.Range
		R           *lsp.Range `json:"range"`
		Placeholder string     `json:"placeholder"`
		Default     bool       `json:"defaultBehavior"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, "", false, err
	}
	switch {
	case res.R != nil:
		return res.R, res.Placeholder, true, nil
	case res.Default:
		return nil, "", true, nil
	}
	r := res.Range
	return &r, "", true, nil
}

// Rename asks for the edits that rename the symbol at pos.
func (c *Client) Rename(ctx context.Context, uri string, pos lsp.Position, name string) (WorkspaceEdit, error) {
	if c.Caps.RenameProvider == nil {
		return WorkspaceEdit{}, ErrUnsupported
	}
	var raw json.RawMessage
	if err := c.Call(ctx, Rename, &lsp.RenameParams{TextDocumentPositionParams: positionParams(uri, pos), NewName: name}, &raw); err != nil {
		return WorkspaceEdit{}, err
	}
	return ParseWorkspaceEdit(raw)
}

// Command is a command the server runs on workspace/executeCommand.
type Command struct {
	Title     string            `json:"title"`
	Command   string            `json:"command"`
	Arguments []json.RawMessage `json:"arguments,omitempty"`
}

// Action is a code action, or a bare command offered as one.
type Action struct {
	Title     string
	Kind      string
	Preferred bool
	// Disabled says why the action cannot be applied, if it cannot.
	Disabled string
	Edit     *WorkspaceEdit
	Command  *Command
	// raw is the action as sent, for codeAction/resolve.
	raw json.RawMessage
}

// CodeActions asks for the actions for a range, given the diagnostics in
// it.
func (c *Client) CodeActions(ctx context.Context, uri string, rng lsp.Range, diags []lsp.Diagnostic) ([]Action, error) {
	if c.Caps.CodeActionProvider == nil {
		return nil, ErrUnsupported
	}
	if diags == nil {
		diags = []lsp.Diagnostic{}
	}
	invoked := lsp.CodeActionInvoked
	params := &lsp.CodeActionParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Range: rng,
		Context: lsp.CodeActionContext{Diagnostics: diags, TriggerKind: &invoked}}
	var raw []json.RawMessage
	if err := c.Call(ctx, CodeAction, params, &raw); err != nil {
		return nil, err
	}
	var out []Action
	for _, r := range raw {
		a, err := parseAction(r)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func parseAction(raw json.RawMessage) (Action, error) {
	var a struct {
		Title     string                   `json:"title"`
		Kind      string                   `json:"kind"`
		Preferred bool                     `json:"isPreferred"`
		Disabled  *struct{ Reason string } `json:"disabled"`
		Edit      json.RawMessage          `json:"edit"`
		Command   json.RawMessage          `json:"command"`
		Arguments []json.RawMessage        `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return Action{}, err
	}
	out := Action{Title: a.Title, Kind: a.Kind, Preferred: a.Preferred, raw: raw}
	if a.Disabled != nil {
		out.Disabled = a.Disabled.Reason
		if out.Disabled == "" {
			out.Disabled = "disabled"
		}
	}
	var name string
	if json.Unmarshal(a.Command, &name) == nil { // a bare Command
		out.Command = &Command{Title: a.Title, Command: name, Arguments: a.Arguments}
		out.raw = nil // a command is not resolved
		return out, nil
	}
	if len(a.Command) > 0 && string(a.Command) != "null" {
		var cmd Command
		if err := json.Unmarshal(a.Command, &cmd); err != nil {
			return Action{}, err
		}
		out.Command = &cmd
	}
	if len(a.Edit) > 0 && string(a.Edit) != "null" {
		we, err := ParseWorkspaceEdit(a.Edit)
		if err != nil {
			return Action{}, err
		}
		out.Edit = &we
	}
	return out, nil
}

// Resolve fills in an action's edit when the server sends it lazily.
func (c *Client) Resolve(ctx context.Context, a Action) (Action, error) {
	p := c.Caps.CodeActionProvider
	if a.Edit != nil || a.raw == nil || p == nil || !p.ResolveProvider {
		return a, nil
	}
	var raw json.RawMessage
	if err := c.Call(ctx, "codeAction/resolve", a.raw, &raw); err != nil {
		return a, err
	}
	return parseAction(raw)
}

// Execute runs a server command. Edits it makes arrive as ApplyEdit.
//
// The arguments are always sent, [] for none: the protocol makes them
// optional, but GitHub Copilot's server refuses a command without them.
func (c *Client) Execute(ctx context.Context, cmd Command) error {
	_, err := c.ExecuteResult(ctx, cmd)
	return err
}

// ExecuteResult runs a command, as Execute, and returns what the server
// answered: null for most commands.
func (c *Client) ExecuteResult(ctx context.Context, cmd Command) (json.RawMessage, error) {
	return c.ExecuteWithProgress(ctx, cmd, "")
}

// ExecuteWithProgress runs a command, as ExecuteResult, and gives the
// server a token of hang's to report the command's work on: commands
// such as running tests go on after they answered, and their progress
// says when they end.
func (c *Client) ExecuteWithProgress(ctx context.Context, cmd Command, token string) (json.RawMessage, error) {
	args := cmd.Arguments
	if args == nil {
		args = []json.RawMessage{}
	}
	params := struct {
		Command       string            `json:"command"`
		Arguments     []json.RawMessage `json:"arguments"`
		WorkDoneToken string            `json:"workDoneToken,omitempty"`
	}{cmd.Command, args, token}
	var raw json.RawMessage
	err := c.Call(ctx, ExecuteCommand, params, &raw)
	return raw, err
}

// ClientCommands are the commands of lenses and code actions that hang
// runs itself instead of asking the server to (rust-analyzer's
// runSingle runs a program, which a client does in its own way).
var ClientCommands = []string{"rust-analyzer.runSingle", "rust-analyzer.debugSingle", "rust-analyzer.showReferences", "editor.action.showReferences", "zirric.debugTest"}

// ShowReferences reads the arguments of rust-analyzer.showReferences and
// VS Code's editor.action.showReferences: a document, a position in it,
// and the places to show.
func ShowReferences(args []json.RawMessage) ([]Location, error) {
	if len(args) < 3 {
		return nil, fmt.Errorf("showReferences takes a document, a position and locations, got %d arguments", len(args))
	}
	return parseLocations(args[2])
}

// Commands are the commands the server runs with workspace/executeCommand
// (executeCommandProvider): workspace-wide actions such as organizing
// imports or reloading a project.
func (c *Client) Commands() []string {
	if c.Caps.ExecuteCommandProvider == nil {
		return nil
	}
	return c.Caps.ExecuteCommandProvider.Commands
}
