package editor

import (
	"strings"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// commentObject selects the comment around the cursor, by the language's
// comment tokens: a block comment, the run of lines that are line
// comments, or a comment after code at the end of the line. Inside is
// its text without the tokens and the space around it; around is the
// whole comment, its lines whole for a run of comment lines. Helix needs
// a syntax tree for this; hang reads the tokens.
func (e *Editor) commentObject(r text.Range, around bool) text.Range {
	t := e.text
	pos := r.Cursor(t)
	from, to, ok := e.blockCommentAt(pos, around)
	if !ok {
		from, to, ok = e.lineCommentAt(pos, around)
	}
	if !ok || from >= to {
		return r
	}
	if r.Forward() {
		return text.Range{Anchor: from, Head: to}
	}
	return text.Range{Anchor: to, Head: from}
}

func (e *Editor) lineTokens() []string {
	if len(e.comments.Line) == 0 && len(e.comments.Block) == 0 {
		return []string{"#"} // an unknown language, as the comment commands
	}
	return e.comments.Line
}

func (e *Editor) blockTokens() []BlockComment {
	if len(e.comments.Line) == 0 && len(e.comments.Block) == 0 {
		return defaultBlockComment
	}
	return e.comments.Block
}

// blockCommentAt finds the block comment around pos.
func (e *Editor) blockCommentAt(pos int, around bool) (int, int, bool) {
	t := e.text
	// Comments rarely span far: look a few thousand bytes either way.
	lo, hi := max(0, pos-4096), min(t.Len(), pos+4096)
	s := t.Slice(lo, hi)
	at := pos - lo
	for _, b := range e.blockTokens() {
		// The last start at or before the cursor, without an end between.
		start := strings.LastIndex(s[:min(len(s), at+len(b.Start))], b.Start)
		if start < 0 || start > at {
			continue
		}
		if end := strings.Index(s[start+len(b.Start):], b.End); end >= 0 {
			end += start + len(b.Start)
			if end+len(b.End) <= at {
				continue // that comment ended before the cursor
			}
			if around {
				return lo + start, lo + end + len(b.End), true
			}
			from, to := trimSpace(t, lo+start+len(b.Start), lo+end)
			return from, to, true
		}
	}
	return 0, 0, false
}

// lineCommentAt finds the line comment around pos: a run of comment lines
// or a comment after code.
func (e *Editor) lineCommentAt(pos int, around bool) (int, int, bool) {
	t := e.text
	tokens := e.lineTokens()
	// commentStart is where a line's comment token starts when the line
	// is a comment, after its indentation.
	commentStart := func(line int) (int, string, bool) {
		start := t.LineStart(line)
		s := strings.TrimRight(t.Slice(start, t.LineStart(line+1)), "\r\n")
		body := strings.TrimLeft(s, " \t")
		for _, tok := range tokens {
			if tok != "" && strings.HasPrefix(body, tok) {
				return start + len(s) - len(body), tok, true
			}
		}
		return 0, "", false
	}
	lineEnd := func(line int) int {
		start := t.LineStart(line)
		return start + len(strings.TrimRight(t.Slice(start, t.LineStart(line+1)), "\r\n"))
	}
	line := t.ByteToLine(pos)
	if _, _, ok := commentStart(line); ok {
		first, last := line, line
		for first > 0 {
			if _, _, ok := commentStart(first - 1); !ok {
				break
			}
			first--
		}
		for last+1 < t.LenLines() {
			if _, _, ok := commentStart(last + 1); !ok {
				break
			}
			last++
		}
		if around {
			return t.LineStart(first), t.LineStart(last + 1), true
		}
		firstAt, firstTok, _ := commentStart(first)
		from, to := trimSpace(t, firstAt+len(firstTok), lineEnd(last))
		return from, to, true
	}
	// A comment after code: the cursor at or after its token.
	start := t.LineStart(line)
	s := t.Slice(start, lineEnd(line))
	best := -1
	var bestTok string
	for _, tok := range tokens {
		if i := strings.Index(s, tok); tok != "" && i >= 0 && start+i <= pos && (best < 0 || i < best) {
			best, bestTok = i, tok
		}
	}
	if best < 0 {
		return 0, 0, false
	}
	if around {
		return start + best, lineEnd(line), true
	}
	from, to := trimSpace(t, start+best+len(bestTok), lineEnd(line))
	return from, to, true
}
