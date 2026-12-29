package editor

import (
	"strings"
	"unicode"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// BlockComment is a pair of block comment tokens, like /* and */.
type BlockComment struct{ Start, End string }

// CommentTokens are a language's comment tokens: the first line token is
// the one inserted. Both empty mean the language is unknown, which uses
// # and /* */, as Helix does.
type CommentTokens struct {
	Line  []string
	Block []BlockComment
}

// SetCommentTokens sets the tokens the comment commands use.
func (e *Editor) SetCommentTokens(c CommentTokens) { e.comments = c }

var defaultBlockComment = []BlockComment{{"/*", "*/"}}

// The comment commands, ported from Helix 25.07 (helix-core comment.rs).
var (
	ToggleComments = &Action{Name: "toggle_comments", Help: "Comment/uncomment selections", Run: func(e *Editor, c Ctx) {
		e.toggleComments(func(line string, block []BlockComment) (text.ChangeSet, *text.Selection) {
			t, sel := e.text, e.sel
			if line != "" && block == nil {
				return toggleLineComments(t, sel, line), nil
			}
			split := splitLinesOfSelection(t, sel)
			tokens := block
			if tokens == nil {
				tokens = defaultBlockComment
			}
			lineCommented, lineChanges := findBlockComments(tokens, t, split)
			if lineCommented {
				cs, _ := blockCommentChanges(t, split, true, lineChanges)
				return cs, nil
			}
			commented, changes := findBlockComments(tokens, t, sel)
			if commented {
				cs, _ := blockCommentChanges(t, sel, true, changes)
				return cs, nil
			}
			if line == "" && block != nil {
				cs, _ := blockCommentChanges(t, split, false, lineChanges)
				return cs, nil
			}
			return toggleLineComments(t, sel, line), nil
		})
	}}
	ToggleLineComments = &Action{Name: "toggle_line_comments", Help: "Line comment/uncomment selections", Run: func(e *Editor, c Ctx) {
		e.toggleComments(func(line string, block []BlockComment) (text.ChangeSet, *text.Selection) {
			if line == "" && block != nil {
				return toggleBlockComments(e.text, splitLinesOfSelection(e.text, e.sel), block)
			}
			return toggleLineComments(e.text, e.sel, line), nil
		})
	}}
	ToggleBlockComments = &Action{Name: "toggle_block_comments", Help: "Block comment/uncomment selections", Run: func(e *Editor, c Ctx) {
		e.toggleComments(func(line string, block []BlockComment) (text.ChangeSet, *text.Selection) {
			if line != "" && block == nil {
				return toggleLineComments(e.text, e.sel, line), nil
			}
			if block == nil {
				block = defaultBlockComment
			}
			return toggleBlockComments(e.text, e.sel, block)
		})
	}}
)

func (e *Editor) toggleComments(f func(line string, block []BlockComment) (text.ChangeSet, *text.Selection)) {
	line := ""
	if len(e.comments.Line) > 0 {
		line = e.comments.Line[0]
	}
	cs, sel := f(line, e.comments.Block)
	e.Apply(cs, sel)
	e.exitSelectMode()
}

// firstNonSpace and lastNonSpace are byte offsets into s of its first
// non-whitespace rune and just after its last; false if there is none.
func firstNonSpace(s string) (int, bool) {
	i := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsSpace(r) })
	return i, i >= 0
}

func endNonSpace(s string) int {
	return len(strings.TrimRightFunc(s, unicode.IsSpace))
}

// lineText is line's text with its line break.
func lineText(t text.Rope, line int) (int, string) {
	start := t.LineStart(line)
	return start, t.Slice(start, lineStartOrEnd(t, line+1))
}

func toggleLineComments(t text.Rope, sel text.Selection, token string) text.ChangeSet {
	if token == "" {
		token = "#"
	}
	var lines []int
	minNext := 0
	for _, r := range sel.Ranges {
		first, last := r.LineRange(t)
		first = min(max(first, minNext), t.LenLines())
		end := min(last+1, t.LenLines())
		for l := first; l < end; l++ {
			lines = append(lines, l)
		}
		minNext = end
	}
	commented, margin, col := true, 1, -1
	var change []int
	for _, l := range lines {
		_, s := lineText(t, l)
		pos, ok := firstNonSpace(s)
		if !ok {
			continue
		}
		if col < 0 || pos < col {
			col = pos
		}
		if s[pos:min(pos+len(token), len(s))] != token {
			commented = false
		}
		if pos+len(token) >= len(s) || s[pos+len(token)] != ' ' {
			margin = 0
		}
		change = append(change, l)
	}
	var edits []text.Edit
	for _, l := range change {
		pos := t.LineStart(l) + col
		if commented {
			edits = append(edits, text.Edit{From: pos, To: min(pos+len(token)+margin, t.Len())})
		} else {
			edits = append(edits, text.Edit{From: pos, To: pos, Text: token + " "})
		}
	}
	return text.NewChangeSet(t.Len(), edits)
}

type commentState uint8

const (
	commentWhitespace commentState = iota
	commentUncommented
	commentCommented
)

type commentChange struct {
	state                  commentState
	r                      text.Range
	start, end             int // first non-space byte, and just after the last, in the range
	startMargin, endMargin bool
	startToken, endToken   string
}

func findBlockComments(tokens []BlockComment, t text.Rope, sel text.Selection) (bool, []commentChange) {
	commented, onlySpace := true, true
	def := tokens[0]
	sorted := append([]BlockComment(nil), tokens...)
	// Longest start token first, then longest end token.
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0; j-- {
			a, b := sorted[j-1], sorted[j]
			if len(b.Start) > len(a.Start) || len(b.Start) == len(a.Start) && len(b.End) > len(a.End) {
				sorted[j-1], sorted[j] = b, a
			}
		}
	}
	var out []commentChange
	for _, r := range sel.Ranges {
		s := r.Fragment(t)
		start, ok := firstNonSpace(s)
		if !ok {
			out = append(out, commentChange{state: commentWhitespace, r: r})
			continue
		}
		onlySpace = false
		end := endNonSpace(s)
		ch := commentChange{state: commentUncommented, r: r, start: start, end: end, startToken: def.Start, endToken: def.End}
		for _, tok := range sorted {
			if end-start < len(tok.Start)+len(tok.End) {
				continue
			}
			if s[start:start+len(tok.Start)] == tok.Start && s[end-len(tok.End):end] == tok.End {
				after := start + len(tok.Start)
				before := max(end-1-len(tok.End), 0)
				ch.state = commentCommented
				ch.startToken, ch.endToken = tok.Start, tok.End
				ch.startMargin = after < len(s) && s[after] == ' '
				ch.endMargin = after != before && s[before] == ' '
				break
			}
		}
		if ch.state == commentUncommented {
			commented = false
		}
		out = append(out, ch)
	}
	if onlySpace {
		commented = false
	}
	return commented, out
}

func blockCommentChanges(t text.Rope, sel text.Selection, commented bool, changes []commentChange) (text.ChangeSet, []text.Range) {
	var edits []text.Edit
	var ranges []text.Range
	offs := 0
	for _, c := range changes {
		from := c.r.From()
		if commented {
			if c.state == commentCommented {
				edits = append(edits,
					text.Edit{From: from + c.start, To: from + c.start + len(c.startToken) + boolInt(c.startMargin)},
					text.Edit{From: from + c.end - len(c.endToken) - boolInt(c.endMargin), To: from + c.end})
			}
			continue
		}
		if c.state == commentUncommented {
			edits = append(edits,
				text.Edit{From: from + c.start, To: from + c.start, Text: c.startToken + " "},
				text.Edit{From: from + c.end, To: from + c.end, Text: " " + c.endToken})
			offset := len(c.startToken) + len(c.endToken) + 2
			nr := text.Range{Anchor: from + offs, Head: from + offs + c.end + offset}
			if c.r.Head < c.r.Anchor {
				nr = nr.Flip()
			}
			ranges = append(ranges, nr)
			offs += offset
			continue
		}
		ranges = append(ranges, text.Range{Anchor: c.r.From() + offs, Head: c.r.To() + offs})
	}
	return text.NewChangeSet(t.Len(), edits), ranges
}

func toggleBlockComments(t text.Rope, sel text.Selection, tokens []BlockComment) (text.ChangeSet, *text.Selection) {
	commented, changes := findBlockComments(tokens, t, sel)
	cs, ranges := blockCommentChanges(t, sel, commented, changes)
	if commented {
		return cs, nil
	}
	ns := text.Selection{Ranges: ranges, Primary: sel.Primary}.Normalize()
	return cs, &ns
}

// splitLinesOfSelection is one range per line the selection touches, line
// break included.
func splitLinesOfSelection(t text.Rope, sel text.Selection) text.Selection {
	var ranges []text.Range
	for _, r := range sel.Ranges {
		first, last := r.LineRange(t)
		for l := first; l <= last; l++ {
			ranges = append(ranges, text.Range{Anchor: t.LineStart(l), Head: lineStartOrEnd(t, l+1)})
		}
	}
	return text.Selection{Ranges: ranges}.Normalize()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
