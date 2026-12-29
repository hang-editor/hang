package lsp

import (
	"context"
	"encoding/json"
	"strings"

	"typefox.dev/lsp"
)

// InlayHint asks for the hints shown inside a range of a document.
const InlayHint = "textDocument/inlayHint"

// Hint is text shown at a position that is not part of the document, such
// as a type or a parameter name.
type Hint struct {
	Position lsp.Position
	Label    string
	// Kind is 1 for types, 2 for parameters, 0 when the server does not
	// say.
	Kind              int
	PadLeft, PadRight bool
}

// InlayHints returns the hints in rng.
func (c *Client) InlayHints(ctx context.Context, uri string, rng lsp.Range) ([]Hint, error) {
	if c.Caps.InlayHintProvider == nil {
		return nil, ErrUnsupported
	}
	var raw json.RawMessage
	params := &lsp.InlayHintParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Range: rng}
	if err := c.Call(ctx, InlayHint, params, &raw); err != nil {
		return nil, err
	}
	return parseHints(raw)
}

// parseHints reads InlayHint[], whose labels are strings or lists of
// parts.
func parseHints(raw json.RawMessage) ([]Hint, error) {
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	var items []struct {
		Position     lsp.Position    `json:"position"`
		Label        json.RawMessage `json:"label"`
		Kind         int             `json:"kind"`
		PaddingLeft  bool            `json:"paddingLeft"`
		PaddingRight bool            `json:"paddingRight"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]Hint, 0, len(items))
	for _, it := range items {
		h := Hint{Position: it.Position, Kind: it.Kind, PadLeft: it.PaddingLeft, PadRight: it.PaddingRight}
		if json.Unmarshal(it.Label, &h.Label) != nil {
			var parts []struct {
				Value string `json:"value"`
			}
			if err := json.Unmarshal(it.Label, &parts); err != nil {
				return nil, err
			}
			for _, p := range parts {
				h.Label += p.Value
			}
		}
		h.Label = strings.ReplaceAll(h.Label, "\n", " ")
		out = append(out, h)
	}
	return out, nil
}
