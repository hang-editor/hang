package lsp

import (
	"context"
	"encoding/json"
	"strings"

	"typefox.dev/lsp"
)

// Formatting requests.
const (
	Formatting       = "textDocument/formatting"
	RangeFormatting  = "textDocument/rangeFormatting"
	RangesFormatting = "textDocument/rangesFormatting"
)

// FormatRanges asks for the edits that format several ranges at once
// (LSP 3.18), for servers that support it.
func (c *Client) FormatRanges(ctx context.Context, uri string, rngs []lsp.Range, opts lsp.FormattingOptions) ([]lsp.TextEdit, error) {
	if !c.Supports(RangesFormatting) {
		return nil, ErrUnsupported
	}
	var raw json.RawMessage
	err := c.Call(ctx, RangesFormatting, &lsp.DocumentRangesFormattingParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Ranges: rngs, Options: opts}, &raw)
	if err != nil {
		return nil, err
	}
	var edits []lsp.TextEdit
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	err = json.Unmarshal(raw, &edits)
	return edits, err
}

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

// OnTypeFormatting asks for edits after a trigger character is typed.
const OnTypeFormatting = "textDocument/onTypeFormatting"

// OnTypeTriggers are the characters after which the server formats.
func (c *Client) OnTypeTriggers() []string {
	o := c.Caps.DocumentOnTypeFormattingProvider
	if o == nil {
		return nil
	}
	return append([]string{o.FirstTriggerCharacter}, o.MoreTriggerCharacter...)
}

// FormatOnType asks for the edits after ch was typed, with pos just after
// it.
func (c *Client) FormatOnType(ctx context.Context, uri string, pos lsp.Position, ch string, opts lsp.FormattingOptions) ([]lsp.TextEdit, error) {
	if c.Caps.DocumentOnTypeFormattingProvider == nil {
		return nil, ErrUnsupported
	}
	var edits []lsp.TextEdit
	err := c.Call(ctx, OnTypeFormatting, &lsp.DocumentOnTypeFormattingParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)},
		Position: pos, Ch: ch, Options: opts}, &edits)
	return edits, err
}
