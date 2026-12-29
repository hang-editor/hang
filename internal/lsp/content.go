package lsp

import (
	"context"
	"slices"
	"strings"

	"typefox.dev/lsp"
)

// TextDocumentContent asks for a document that is not a file, such as
// one inside a library archive (LSP 3.18).
const TextDocumentContent = "workspace/textDocumentContent"

// ContentRefresh says that a document from TextDocumentContent changed
// and should be asked for again.
type ContentRefresh struct {
	Client *Client
	URI    string
}

// ContentSchemes lists the URI schemes whose documents the server
// provides.
func (c *Client) ContentSchemes() []string {
	w := c.Caps.Workspace
	if w == nil || w.TextDocumentContent == nil {
		return nil
	}
	if o := w.TextDocumentContent.TextDocumentContentOptions; o != nil {
		return o.Schemes
	}
	if o := w.TextDocumentContent.TextDocumentContentRegistrationOptions; o != nil {
		return o.Schemes
	}
	return nil
}

// ProvidesContent says whether the server provides the document of uri.
func (c *Client) ProvidesContent(uri string) bool {
	scheme, _, ok := strings.Cut(uri, ":")
	return ok && slices.Contains(c.ContentSchemes(), scheme)
}

// Content asks for the text of a document the server provides.
func (c *Client) Content(ctx context.Context, uri string) (string, error) {
	if !c.ProvidesContent(uri) {
		return "", ErrUnsupported
	}
	var out lsp.TextDocumentContentResult
	err := c.Call(ctx, TextDocumentContent, &lsp.TextDocumentContentParams{URI: lsp.DocumentURI(uri)}, &out)
	return out.Text, err
}
