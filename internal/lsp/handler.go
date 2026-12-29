package lsp

import (
	"context"
	"encoding/json"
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

func (h *handler) ShowMessageRequest(_ context.Context, p *lsp.ShowMessageRequestParams) (*lsp.MessageActionItem, error) {
	h.c.send(Message{Client: h.c, Type: p.Type, Text: p.Message})
	return nil, nil // no action chosen, until hang can ask
}

func (h *handler) WorkspaceFolders(context.Context) ([]lsp.WorkspaceFolder, error) {
	return []lsp.WorkspaceFolder{{URI: URI(h.c.Root), Name: filepath.Base(h.c.Root)}}, nil
}

func (h *handler) Configuration(_ context.Context, p *lsp.ParamConfiguration) ([]lsp.LSPAny, error) {
	out := make([]lsp.LSPAny, len(p.Items))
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

func (h *handler) ShowDocument(context.Context, *lsp.ShowDocumentParams) (*lsp.ShowDocumentResult, error) {
	return &lsp.ShowDocumentResult{Success: false}, nil
}

func (h *handler) LogTrace(context.Context, *lsp.LogTraceParams) error                   { return nil }
func (h *handler) Progress(context.Context, *lsp.ProgressParams) error                   { return nil }
func (h *handler) RegisterCapability(context.Context, *lsp.RegistrationParams) error     { return nil }
func (h *handler) UnregisterCapability(context.Context, *lsp.UnregistrationParams) error { return nil }
func (h *handler) Event(context.Context, *any) error                                     { return nil }
func (h *handler) WorkDoneProgressCreate(context.Context, *lsp.WorkDoneProgressCreateParams) error {
	return nil
}
func (h *handler) CodeLensRefresh(context.Context) error     { return nil }
func (h *handler) DiagnosticRefresh(context.Context) error   { return nil }
func (h *handler) FoldingRangeRefresh(context.Context) error { return nil }
func (h *handler) InlayHintRefresh(context.Context) error    { return nil }
func (h *handler) InlineValueRefresh(context.Context) error  { return nil }

// SemanticTokensRefresh asks for the tokens of every document again.
func (h *handler) SemanticTokensRefresh(context.Context) error {
	h.c.send(Refresh{Client: h.c})
	return nil
}
func (h *handler) TextDocumentContentRefresh(context.Context, *lsp.TextDocumentContentRefreshParams) error {
	return nil
}
