package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"typefox.dev/lsp"
)

// SemanticTokens asks for the classes of the names in a document.
const SemanticTokens = "textDocument/semanticTokens/full"

// TokenTypes and TokenModifiers are the standard ones, which hang knows.
var (
	TokenTypes = []string{"namespace", "type", "class", "enum", "interface", "struct", "typeParameter", "parameter",
		"variable", "property", "enumMember", "event", "function", "method", "macro", "keyword", "modifier", "comment",
		"string", "number", "regexp", "operator", "decorator", "label"}
	TokenModifiers = []string{"declaration", "definition", "readonly", "static", "deprecated", "abstract", "async",
		"modification", "documentation", "defaultLibrary"}
)

// Token is a classified range of a line, in the client's position
// encoding. Tokens do not span lines.
type Token struct {
	Line, Char, Len uint32
	Type            string
	Modifiers       []string
}

// SemanticTokens returns the tokens of a whole document.
func (c *Client) SemanticTokens(ctx context.Context, uri string) ([]Token, error) {
	p := c.Caps.SemanticTokensProvider
	if p == nil || p.Full == nil {
		return nil, ErrUnsupported
	}
	doc := lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}
	c.tokensMu.Lock()
	last, known := c.tokens[uri]
	c.tokensMu.Unlock()
	delta := p.Full.SemanticTokensFullDelta != nil && p.Full.SemanticTokensFullDelta.Delta
	var raw json.RawMessage
	var err error
	if delta && known && last.id != "" {
		err = c.Call(ctx, SemanticTokensDelta, &lsp.SemanticTokensDeltaParams{TextDocument: doc, PreviousResultID: last.id}, &raw)
	} else {
		err = c.Call(ctx, SemanticTokens, &lsp.SemanticTokensParams{TextDocument: doc}, &raw)
	}
	if err != nil {
		c.forgetTokens(uri)
		return nil, err
	}
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		c.forgetTokens(uri)
		return nil, nil
	}
	var res struct {
		ResultID string    `json:"resultId"`
		Data     *[]uint32 `json:"data"`
		Edits    []struct {
			Start       int      `json:"start"`
			DeleteCount int      `json:"deleteCount"`
			Data        []uint32 `json:"data"`
		} `json:"edits"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		c.forgetTokens(uri)
		return nil, err
	}
	var data []uint32
	if res.Data != nil { // full tokens
		data = *res.Data
	} else { // edits to the last ones, which apply in order of their start
		data, err = applyTokenEdits(last.data, res.Edits)
		if err != nil {
			c.forgetTokens(uri)
			return nil, err
		}
	}
	c.tokensMu.Lock()
	if c.tokens == nil {
		c.tokens = map[string]tokenResult{}
	}
	c.tokens[uri] = tokenResult{res.ResultID, data}
	c.tokensMu.Unlock()
	return DecodeTokens(data, p.Legend), nil
}

// SemanticTokensRange asks for the classes of the names in some lines.
const SemanticTokensRange = "textDocument/semanticTokens/range"

// SemanticTokensIn returns the tokens of a range of a document, which
// servers answer faster than the whole document; they may give tokens
// beyond the range too.
func (c *Client) SemanticTokensIn(ctx context.Context, uri string, rng lsp.Range) ([]Token, error) {
	if !c.Supports(SemanticTokensRange) {
		return nil, ErrUnsupported
	}
	var raw json.RawMessage
	err := c.Call(ctx, SemanticTokensRange, &lsp.SemanticTokensRangeParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Range: rng}, &raw)
	if err != nil {
		return nil, err
	}
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	var res struct {
		Data []uint32 `json:"data"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return DecodeTokens(res.Data, c.Caps.SemanticTokensProvider.Legend), nil
}

// SemanticTokensDelta asks for the changes since the last tokens.
const SemanticTokensDelta = "textDocument/semanticTokens/full/delta"

// tokenResult is a document's last semantic tokens and their result id.
type tokenResult struct {
	id   string
	data []uint32
}

func (c *Client) forgetTokens(uri string) {
	c.tokensMu.Lock()
	delete(c.tokens, uri)
	c.tokensMu.Unlock()
}

// applyTokenEdits splices delta edits into the previous token data. The
// edits refer to the previous data; they must not overlap.
func applyTokenEdits(prev []uint32, edits []struct {
	Start       int      `json:"start"`
	DeleteCount int      `json:"deleteCount"`
	Data        []uint32 `json:"data"`
}) ([]uint32, error) {
	sorted := append(edits[:0:0], edits...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start < sorted[j].Start })
	out := make([]uint32, 0, len(prev))
	at := 0
	for _, e := range sorted {
		if e.Start < at || e.Start+e.DeleteCount > len(prev) || e.DeleteCount < 0 {
			return nil, fmt.Errorf("semantic token edit %d+%d does not fit %d numbers", e.Start, e.DeleteCount, len(prev))
		}
		out = append(out, prev[at:e.Start]...)
		out = append(out, e.Data...)
		at = e.Start + e.DeleteCount
	}
	return append(out, prev[at:]...), nil
}

// DecodeTokens reads the relative encoding: five numbers per token, its
// line and start relative to the previous one, its length, type and
// modifier bits, with names from the legend.
func DecodeTokens(data []uint32, legend lsp.SemanticTokensLegend) []Token {
	out := make([]Token, 0, len(data)/5)
	var line, char uint32
	for i := 0; i+4 < len(data); i += 5 {
		if data[i] > 0 {
			line += data[i]
			char = data[i+1]
		} else {
			char += data[i+1]
		}
		t := Token{Line: line, Char: char, Len: data[i+2]}
		if n := int(data[i+3]); n < len(legend.TokenTypes) {
			t.Type = legend.TokenTypes[n]
		}
		for bit, name := range legend.TokenModifiers {
			if bit < 32 && data[i+4]&(1<<bit) != 0 {
				t.Modifiers = append(t.Modifiers, name)
			}
		}
		out = append(out, t)
	}
	return out
}
