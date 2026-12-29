package lsp

import (
	"context"
	"encoding/json"
	"sort"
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
	// Doc is the documentation, markdown or plain text.
	Doc string
	// Commit are the characters that accept the item when typed while it
	// is selected, and are then typed after it.
	Commit []string
	// Command runs after the item was inserted.
	Command *Command
	// Inline marks an inline completion (textDocument/inlineCompletion),
	// shown in the menu as the others.
	Inline bool
	// raw is the item as the server sent it, for completionItem/resolve.
	raw json.RawMessage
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
	res, err := parseCompletions(raw)
	// Without their own, items take the server's commit characters.
	if all := c.Caps.CompletionProvider.AllCommitCharacters; len(all) > 0 {
		for i := range res.Items {
			if res.Items[i].Commit == nil {
				res.Items[i].Commit = all
			}
		}
	}
	return res, err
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
		Documentation    json.RawMessage        `json:"documentation"`
		Data             json.RawMessage        `json:"data"`
		CommitCharacters *[]string              `json:"commitCharacters"`
		Command          *Command               `json:"command"`
	}
	var list struct {
		Incomplete bool              `json:"isIncomplete"`
		Raw        []json.RawMessage `json:"items"`
		Defaults   struct {
			EditRange        json.RawMessage      `json:"editRange"`
			InsertTextFormat lsp.InsertTextFormat `json:"insertTextFormat"`
			Data             json.RawMessage      `json:"data"`
			CommitCharacters []string             `json:"commitCharacters"`
		} `json:"itemDefaults"`
		Items []item
	}
	if strings.HasPrefix(s, "[") {
		if err := json.Unmarshal(raw, &list.Raw); err != nil {
			return Completions{}, err
		}
	} else if err := json.Unmarshal(raw, &list); err != nil {
		return Completions{}, err
	}
	list.Items = make([]item, len(list.Raw))
	for i, r := range list.Raw {
		if err := json.Unmarshal(r, &list.Items[i]); err != nil {
			return Completions{}, err
		}
		// An item without data gets the list's, for resolving.
		if list.Items[i].Data == nil && len(list.Defaults.Data) > 0 {
			var fields map[string]json.RawMessage
			if json.Unmarshal(r, &fields) == nil {
				fields["data"] = list.Defaults.Data
				list.Raw[i], _ = json.Marshal(fields)
			}
		}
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
	for n, it := range list.Items {
		ci := CompletionItem{Label: it.Label, Kind: it.Kind, Detail: it.Detail, SortText: it.SortText,
			FilterText: it.FilterText, Insert: it.Label, Additional: it.Additional, Deprecated: it.Deprecated,
			Command: it.Command, raw: list.Raw[n]}
		if len(it.Documentation) > 0 && string(it.Documentation) != "null" {
			ci.Doc = hoverContents(it.Documentation)
		}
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
		// An item's own commit characters replace the list's.
		if it.CommitCharacters != nil {
			ci.Commit = *it.CommitCharacters
		} else {
			ci.Commit = list.Defaults.CommitCharacters
		}
		out.Items = append(out.Items, ci)
	}
	return out, nil
}

// Snippet expands LSP snippet syntax to plain text. It returns the text
// and the range of the first tabstop to select: the lowest numbered one
// above zero, else $0, else the end.
func Snippet(s string) (string, int, int) {
	out, stops := SnippetStops(s)
	return out, stops[0][0].From, stops[0][0].To
}

// Span is a byte range in an expanded snippet.
type Span struct{ From, To int }

// SnippetStops expands LSP snippet syntax to plain text and returns its
// tabstops in the order they are visited: $1, $2, ... then $0, or the end
// of the text when there is no $0. Each stop lists every place it
// appears, for mirrored tabstops.
func SnippetStops(s string) (string, [][]Span) {
	out, stops := expandSnippet(s)
	byNumber := map[int][]Span{}
	var numbers []int
	for _, st := range stops {
		if _, ok := byNumber[st.n]; !ok && st.n > 0 {
			numbers = append(numbers, st.n)
		}
		byNumber[st.n] = append(byNumber[st.n], Span{st.from, st.to})
	}
	sort.Ints(numbers)
	var order [][]Span
	for _, n := range numbers {
		order = append(order, byNumber[n])
	}
	if last, ok := byNumber[0]; ok {
		order = append(order, last[:1])
	} else {
		order = append(order, []Span{{len(out), len(out)}})
	}
	return out, order
}

func expandSnippet(s string) (string, []snippetStop) {
	var b strings.Builder
	type stop = snippetStop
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
	return b.String(), stops
}

type snippetStop struct{ n, from, to int }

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

// CompletionResolve asks for the rest of a completion item.
const CompletionResolve = "completionItem/resolve"

// CanResolve tells whether the server fills in items on request.
func (c *Client) CanResolve(it CompletionItem) bool {
	p := c.Caps.CompletionProvider
	return it.raw != nil && p != nil && p.ResolveProvider
}

// ResolveCompletion asks the server for an item's documentation, detail
// and additional edits. The rest of the item stays as it was.
func (c *Client) ResolveCompletion(ctx context.Context, it CompletionItem) (CompletionItem, error) {
	if !c.CanResolve(it) {
		return it, ErrUnsupported
	}
	var raw json.RawMessage
	if err := c.Call(ctx, CompletionResolve, it.raw, &raw); err != nil {
		return it, err
	}
	res, err := parseCompletions(append(append(json.RawMessage("["), raw...), ']'))
	if err != nil || len(res.Items) != 1 {
		return it, err
	}
	r := res.Items[0]
	if r.Detail != "" {
		it.Detail = r.Detail
	}
	if r.Doc != "" {
		it.Doc = r.Doc
	}
	if len(r.Additional) > 0 {
		it.Additional = r.Additional
	}
	return it, nil
}

// InlineComplete asks for inline completions (textDocument/
// inlineCompletion, LSP 3.18) at a position of the document's version,
// as GitHub Copilot's server answers them. They come back as completion
// items: the first line is the label, the whole suggestion replaces the
// item's range. manual is set when asked for, not while typing.
func (c *Client) InlineComplete(ctx context.Context, uri string, version int32, pos lsp.Position, manual bool, tabSize int, spaces bool) ([]CompletionItem, error) {
	if c.Caps.InlineCompletionProvider == nil {
		return nil, ErrUnsupported
	}
	kind := 2 // automatic
	if manual {
		kind = 1 // invoked
	}
	params := map[string]any{
		"textDocument":      map[string]any{"uri": uri, "version": version},
		"position":          pos,
		"context":           map[string]any{"triggerKind": kind},
		"formattingOptions": map[string]any{"tabSize": tabSize, "insertSpaces": spaces},
	}
	var raw json.RawMessage
	if err := c.Call(ctx, InlineCompletion, params, &raw); err != nil {
		return nil, err
	}
	return parseInlineCompletions(raw, c.Config.Name)
}

// parseInlineCompletions reads InlineCompletionList | InlineCompletionItem[]
// | null; insertText is a string or a snippet StringValue.
func parseInlineCompletions(raw json.RawMessage, server string) ([]CompletionItem, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil, nil
	}
	type item struct {
		InsertText json.RawMessage `json:"insertText"`
		FilterText string          `json:"filterText"`
		Range      *lsp.Range      `json:"range"`
		Command    *Command        `json:"command"`
	}
	var list struct {
		Items []item `json:"items"`
	}
	if strings.HasPrefix(s, "[") {
		if err := json.Unmarshal(raw, &list.Items); err != nil {
			return nil, err
		}
	} else if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	var out []CompletionItem
	for _, it := range list.Items {
		var text string
		snippet := false
		if json.Unmarshal(it.InsertText, &text) != nil {
			var sv struct {
				Kind  string `json:"kind"`
				Value string `json:"value"`
			}
			if json.Unmarshal(it.InsertText, &sv) != nil {
				continue
			}
			text, snippet = sv.Value, sv.Kind == "snippet"
		}
		text = strings.ReplaceAll(text, "\r\n", "\n")
		if strings.TrimSpace(text) == "" {
			continue
		}
		label := strings.TrimSpace(text)
		if first, _, more := strings.Cut(label, "\n"); more {
			label = strings.TrimSpace(first) + " …"
		}
		filter := it.FilterText
		if filter == "" {
			filter = text
		}
		out = append(out, CompletionItem{Label: label, Detail: server, Kind: lsp.TextCompletion, SortText: "\uffff" + label,
			FilterText: filter, Insert: text, Snippet: snippet, Edit: it.Range, Command: it.Command, Inline: true})
	}
	return out, nil
}
