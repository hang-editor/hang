package lsp

import (
	"context"
	"encoding/json"
	"strings"

	"typefox.dev/lsp"
)

// Completion is a list of completion candidates.
const Completion = "textDocument/completion"

// CompletionItem is one candidate, with the list's defaults filled in.
type CompletionItem struct {
	Label      string
	Detail     string
	Kind       lsp.CompletionItemKind
	SortText   string
	FilterText string
	// Insert is the text to insert, a snippet when Snippet is set.
	Insert  string
	Snippet bool
	// Edit replaces Range (the insert range when the server gives both)
	// instead of the word typed so far; nil when there is none.
	Edit *lsp.Range
	// Replace is the replace range of an insert/replace edit.
	Replace    *lsp.Range
	Additional []lsp.TextEdit
	Deprecated bool
}

// Completions is a server's answer.
type Completions struct {
	Items []CompletionItem
	// Incomplete asks for the list again as the user keeps typing.
	Incomplete bool
}

// TriggerCharacters returns the characters after which the server wants
// to complete.
func (c *Client) TriggerCharacters() []string {
	if c.Caps.CompletionProvider == nil {
		return nil
	}
	return c.Caps.CompletionProvider.TriggerCharacters
}

// Complete asks for completions at a position; trigger is the character
// just typed that triggered it, or "" when asked for.
func (c *Client) Complete(ctx context.Context, uri string, pos lsp.Position, trigger string) (Completions, error) {
	if c.Caps.CompletionProvider == nil {
		return Completions{}, ErrUnsupported
	}
	cc := lsp.CompletionContext{TriggerKind: lsp.Invoked}
	if trigger != "" {
		cc = lsp.CompletionContext{TriggerKind: lsp.TriggerCharacter, TriggerCharacter: trigger}
	}
	var raw json.RawMessage
	params := &lsp.CompletionParams{TextDocumentPositionParams: positionParams(uri, pos), Context: cc}
	if err := c.Call(ctx, Completion, params, &raw); err != nil {
		return Completions{}, err
	}
	return parseCompletions(raw)
}

// parseCompletions reads CompletionItem[] | CompletionList | null.
func parseCompletions(raw json.RawMessage) (Completions, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return Completions{}, nil
	}
	type edit struct {
		Range   *lsp.Range `json:"range"`
		Insert  *lsp.Range `json:"insert"`
		Replace *lsp.Range `json:"replace"`
		NewText string     `json:"newText"`
	}
	type item struct {
		Label            string                 `json:"label"`
		Kind             lsp.CompletionItemKind `json:"kind"`
		Detail           string                 `json:"detail"`
		SortText         string                 `json:"sortText"`
		FilterText       string                 `json:"filterText"`
		InsertText       *string                `json:"insertText"`
		InsertTextFormat lsp.InsertTextFormat   `json:"insertTextFormat"`
		TextEdit         *edit                  `json:"textEdit"`
		TextEditText     *string                `json:"textEditText"`
		Additional       []lsp.TextEdit         `json:"additionalTextEdits"`
		Deprecated       bool                   `json:"deprecated"`
		Tags             []int                  `json:"tags"`
	}
	var list struct {
		Incomplete bool   `json:"isIncomplete"`
		Items      []item `json:"items"`
		Defaults   struct {
			EditRange        json.RawMessage      `json:"editRange"`
			InsertTextFormat lsp.InsertTextFormat `json:"insertTextFormat"`
		} `json:"itemDefaults"`
	}
	if strings.HasPrefix(s, "[") {
		if err := json.Unmarshal(raw, &list.Items); err != nil {
			return Completions{}, err
		}
	} else if err := json.Unmarshal(raw, &list); err != nil {
		return Completions{}, err
	}
	// The default edit range is a Range or {insert, replace}.
	var defInsert, defReplace *lsp.Range
	if len(list.Defaults.EditRange) > 0 {
		var e edit
		var r lsp.Range
		if json.Unmarshal(list.Defaults.EditRange, &e) == nil && e.Insert != nil {
			defInsert, defReplace = e.Insert, e.Replace
		} else if json.Unmarshal(list.Defaults.EditRange, &r) == nil {
			defInsert = &r
		}
	}
	out := Completions{Incomplete: list.Incomplete, Items: make([]CompletionItem, 0, len(list.Items))}
	for _, it := range list.Items {
		ci := CompletionItem{Label: it.Label, Kind: it.Kind, Detail: it.Detail, SortText: it.SortText,
			FilterText: it.FilterText, Insert: it.Label, Additional: it.Additional, Deprecated: it.Deprecated}
		for _, tag := range it.Tags {
			ci.Deprecated = ci.Deprecated || tag == 1
		}
		format := it.InsertTextFormat
		if format == 0 {
			format = list.Defaults.InsertTextFormat
		}
		ci.Snippet = format == lsp.SnippetTextFormat
		if it.InsertText != nil {
			ci.Insert = *it.InsertText
		}
		switch e := it.TextEdit; {
		case e != nil && e.Range != nil:
			ci.Insert, ci.Edit = e.NewText, e.Range
		case e != nil && e.Insert != nil:
			ci.Insert, ci.Edit, ci.Replace = e.NewText, e.Insert, e.Replace
		case defInsert != nil:
			if it.TextEditText != nil {
				ci.Insert = *it.TextEditText
			}
			ci.Edit, ci.Replace = defInsert, defReplace
		}
		if ci.SortText == "" {
			ci.SortText = ci.Label
		}
		out.Items = append(out.Items, ci)
	}
	return out, nil
}

// Snippet expands LSP snippet syntax to plain text. It returns the text
// and the range of the first tabstop to select: the lowest numbered one
// above zero, else $0, else the end.
func Snippet(s string) (string, int, int) {
	var b strings.Builder
	type stop struct{ n, from, to int }
	var stops []stop
	var expand func(s string, nested bool) string
	expand = func(s string, nested bool) string {
		for len(s) > 0 {
			c := s[0]
			switch {
			case c == '\\' && len(s) > 1 && strings.ContainsRune(`$}\,|`, rune(s[1])):
				b.WriteByte(s[1])
				s = s[2:]
			case nested && c == '}':
				return s[1:]
			case c == '$' && len(s) > 1 && isDigit(s[1]):
				n, rest := number(s[1:])
				stops = append(stops, stop{n, b.Len(), b.Len()})
				s = rest
			case c == '$' && len(s) > 2 && s[1] == '{' && isDigit(s[2]):
				n, rest := number(s[2:])
				from := b.Len()
				switch {
				case strings.HasPrefix(rest, ":"):
					rest = expand(rest[1:], true)
				case strings.HasPrefix(rest, "|"): // a choice: its first option
					end := strings.IndexAny(rest[1:], ",|")
					if end < 0 {
						end = len(rest) - 1
					}
					b.WriteString(rest[1 : 1+end])
					if i := strings.Index(rest, "|}"); i >= 0 {
						rest = rest[i+2:]
					} else {
						rest = ""
					}
				default:
					rest = strings.TrimPrefix(rest, "}")
				}
				stops = append(stops, stop{n, from, b.Len()})
				s = rest
			case c == '$' && len(s) > 1 && (s[1] == '{' || isIdent(s[1])):
				// A variable: its default, or nothing.
				rest := s[1:]
				if rest[0] == '{' {
					i := 1
					for i < len(rest) && isIdent(rest[i]) {
						i++
					}
					if i < len(rest) && rest[i] == ':' {
						s = expand(rest[i+1:], true)
					} else {
						s = strings.TrimPrefix(rest[i:], "}")
					}
					continue
				}
				i := 0
				for i < len(rest) && isIdent(rest[i]) {
					i++
				}
				s = rest[i:]
			default:
				b.WriteByte(c)
				s = s[1:]
			}
		}
		return ""
	}
	expand(s, false)
	out := b.String()
	best := -1
	for i, st := range stops {
		if st.n > 0 && (best < 0 || st.n < stops[best].n) {
			best = i
		}
	}
	if best < 0 {
		for i, st := range stops {
			if st.n == 0 {
				best = i
			}
		}
	}
	if best < 0 {
		return out, len(out), len(out)
	}
	return out, stops[best].from, stops[best].to
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isIdent(c byte) bool {
	return c == '_' || isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func number(s string) (int, string) {
	n, i := 0, 0
	for i < len(s) && isDigit(s[i]) {
		n = n*10 + int(s[i]-'0')
		i++
	}
	return n, s[i:]
}
