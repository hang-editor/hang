package lsp

import (
	"context"
	"encoding/json"
	"strings"

	"typefox.dev/lsp"
)

// Formatting requests.
const (
	Formatting      = "textDocument/formatting"
	RangeFormatting = "textDocument/rangeFormatting"
)

// FormatOptions says how the document is indented.
func FormatOptions(indent string, tabWidth int) lsp.FormattingOptions {
	if strings.HasPrefix(indent, " ") {
		return lsp.FormattingOptions{TabSize: uint32(len(indent)), InsertSpaces: true}
	}
	return lsp.FormattingOptions{TabSize: uint32(tabWidth)}
}

// Format asks for the edits that format a document, or only rng of it when
// rng is not nil.
func (c *Client) Format(ctx context.Context, uri string, rng *lsp.Range, opts lsp.FormattingOptions) ([]lsp.TextEdit, error) {
	doc := lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}
	var method string
	var params any
	if rng == nil {
		method, params = Formatting, &lsp.DocumentFormattingParams{TextDocument: doc, Options: opts}
	} else {
		method, params = RangeFormatting, &lsp.DocumentRangeFormattingParams{TextDocument: doc, Range: *rng, Options: opts}
	}
	if !c.Supports(method) {
		return nil, ErrUnsupported
	}
	var raw json.RawMessage
	if err := c.Call(ctx, method, params, &raw); err != nil {
		return nil, err
	}
	var edits []lsp.TextEdit
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	err := json.Unmarshal(raw, &edits)
	return edits, err
}
