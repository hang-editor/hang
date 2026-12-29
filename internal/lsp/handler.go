package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"typefox.dev/lsp"
)

// handler answers what the server sends. It advertises nothing it does not
// do: requests for features hang lacks get harmless answers.
type handler struct{ c *Client }

var _ lsp.Client = (*handler)(nil)

func (h *handler) PublishDiagnostics(_ context.Context, p *lsp.PublishDiagnosticsParams) error {
	h.c.send(Diagnostics{Client: h.c, URI: string(p.URI), Version: p.Version, Items: p.Diagnostics})
	return nil
}

func (h *handler) LogMessage(_ context.Context, p *lsp.LogMessageParams) error {
	h.c.send(Message{Client: h.c, Type: p.Type, Text: p.Message, Log: true})
	return nil
}

func (h *handler) ShowMessage(_ context.Context, p *lsp.ShowMessageParams) error {
	h.c.send(Message{Client: h.c, Type: p.Type, Text: p.Message})
	return nil
}

// ShowMessageRequest shows the message, and waits for the program to
// choose one of its actions, if it has any.
func (h *handler) ShowMessageRequest(ctx context.Context, p *lsp.ShowMessageRequestParams) (*lsp.MessageActionItem, error) {
	if len(p.Actions) == 0 {
		h.c.send(Message{Client: h.c, Type: p.Type, Text: p.Message})
		return nil, nil
	}
	actions := make([]string, len(p.Actions))
	for i, a := range p.Actions {
		actions[i] = a.Title
	}
	reply := make(chan int, 1)
	h.c.send(Ask{Client: h.c, Type: p.Type, Text: p.Message, Actions: actions, Reply: reply})
	select {
	case i := <-reply:
		if i < 0 || i >= len(p.Actions) {
			return nil, nil
		}
		return &p.Actions[i], nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (h *handler) WorkspaceFolders(context.Context) ([]lsp.WorkspaceFolder, error) {
	return []lsp.WorkspaceFolder{{URI: URI(h.c.Root), Name: filepath.Base(h.c.Root)}}, nil
}

func (h *handler) Configuration(_ context.Context, p *lsp.ParamConfiguration) ([]lsp.LSPAny, error) {
	out := make([]lsp.LSPAny, len(p.Items))
	h.c.settingsMu.Lock()
	defer h.c.settingsMu.Unlock()
	for i, it := range p.Items {
		out[i] = h.c.Config.Section(it.Section)
	}
	return out, nil
}

// ApplyEdit hands the edit to the program and waits for it to be applied.
func (h *handler) ApplyEdit(ctx context.Context, p *lsp.ApplyWorkspaceEditParams) (*lsp.ApplyWorkspaceEditResult, error) {
	fail := func(err error) (*lsp.ApplyWorkspaceEditResult, error) {
		return &lsp.ApplyWorkspaceEditResult{Applied: false, FailureReason: err.Error()}, nil
	}
	raw, err := json.Marshal(p.Edit)
	if err != nil {
		return fail(err)
	}
	edit, err := ParseWorkspaceEdit(raw)
	if err != nil {
		return fail(err)
	}
	reply := make(chan error, 1)
	h.c.send(ApplyEdit{Client: h.c, Label: p.Label, Edit: edit, Reply: reply})
	select {
	case err := <-reply:
		if err != nil {
			return fail(err)
		}
		return &lsp.ApplyWorkspaceEditResult{Applied: true}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ShowDocument hands the request to the program and waits for its answer.
func (h *handler) ShowDocument(ctx context.Context, p *lsp.ShowDocumentParams) (*lsp.ShowDocumentResult, error) {
	reply := make(chan bool, 1)
	h.c.send(ShowDocument{Client: h.c, URI: string(p.URI), External: p.External, TakeFocus: p.TakeFocus, Selection: p.Selection, Reply: reply})
	select {
	case ok := <-reply:
		return &lsp.ShowDocumentResult{Success: ok}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (h *handler) LogTrace(context.Context, *lsp.LogTraceParams) error { return nil }
func (h *handler) RegisterCapability(_ context.Context, p *lsp.RegistrationParams) error {
	for _, r := range p.Registrations {
		h.c.register(r)
	}
	return nil
}

func (h *handler) UnregisterCapability(_ context.Context, p *lsp.UnregistrationParams) error {
	for _, u := range p.Unregisterations {
		h.c.unregister(u.ID)
	}
	return nil
}
func (h *handler) Event(context.Context, *any) error { return nil }
func (h *handler) WorkDoneProgressCreate(context.Context, *lsp.WorkDoneProgressCreateParams) error {
	return nil
}
func (h *handler) CodeLensRefresh(context.Context) error {
	h.c.send(Refresh{Client: h.c})
	return nil
}
func (h *handler) DiagnosticRefresh(context.Context) error {
	h.c.send(Refresh{Client: h.c})
	return nil
}
func (h *handler) FoldingRangeRefresh(context.Context) error {
	h.c.send(Refresh{Client: h.c})
	return nil
}
func (h *handler) InlayHintRefresh(context.Context) error {
	h.c.send(Refresh{Client: h.c})
	return nil
}
func (h *handler) InlineValueRefresh(context.Context) error { return nil }

// SemanticTokensRefresh asks for the tokens of every document again.
func (h *handler) SemanticTokensRefresh(context.Context) error {
	h.c.send(Refresh{Client: h.c})
	return nil
}
func (h *handler) TextDocumentContentRefresh(_ context.Context, p *lsp.TextDocumentContentRefreshParams) error {
	h.c.send(ContentRefresh{Client: h.c, URI: string(p.URI)})
	return nil
}

// Progress passes work done progress on; other progress (partial results)
// is not asked for.
func (h *handler) Progress(_ context.Context, p *lsp.ProgressParams) error {
	raw, err := json.Marshal(p.Value)
	if err != nil {
		return nil
	}
	var v struct {
		Kind       string  `json:"kind"`
		Title      string  `json:"title"`
		Message    string  `json:"message"`
		Percentage *uint32 `json:"percentage"`
	}
	if json.Unmarshal(raw, &v) != nil || v.Kind == "" {
		return nil
	}
	h.c.send(Progress{Client: h.c, Token: fmt.Sprint(p.Token), Kind: v.Kind, Title: v.Title, Message: v.Message, Percentage: v.Percentage})
	return nil
}
