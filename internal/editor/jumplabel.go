package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// JumpLabel is a character drawn over the text at Pos while g w waits for
// a label.
type JumpLabel struct {
	Pos  int
	Text string
}

// JumpLabelAlphabet are the characters labels are made of, as Helix's
// default jump-label-alphabet.
const JumpLabelAlphabet = "abcdefghijklmnopqrstuvwxyz"

// SetViewport tells the editor the lines a window shows, first and last;
// g w labels the words there. Without one, the whole document counts.
func (e *Editor) SetViewport(first, last int) { e.viewport = [2]int{first, last + 1} }

// JumpLabels are the labels shown while g w waits.
func (e *Editor) JumpLabels() []JumpLabel { return e.jumpLabels }

// GotoWord labels the visible words; typing a label's two characters
// selects that word, as Helix's goto_word (extend_to_word in select mode).
var GotoWord = &Action{Name: "goto_word", Help: "Jump to a two-character label", Run: func(e *Editor, c Ctx) {
	e.jumpToLabel(e.wordCandidates(), e.Mode().Name == "select")
}}

func (e *Editor) visibleRange() (int, int) {
	t := e.text
	if e.viewport == ([2]int{}) {
		return 0, t.Len()
	}
	first := min(e.viewport[0], t.LenLines()-1)
	return t.LineStart(first), lineStartOrEnd(t, e.viewport[1])
}

func wordRuneBefore(t text.Rope, pos int) (int, bool) {
	r, n := t.RuneBefore(pos)
	return n, n > 0 && text.IsWordChar(r)
}

// wordCandidates are the visible words of two or more word characters,
// nearest the primary cursor first, alternating forward and backward, as
// Helix's jump_to_word.
func (e *Editor) wordCandidates() []text.Range {
	t := e.text
	start, end := e.visibleRange()
	limit := len(JumpLabelAlphabet) * len(JumpLabelAlphabet)
	var words []text.Range
	cursor := e.sel.PrimaryRange().Cursor(t)
	fwd, rev := text.Point(cursor), text.Point(cursor)
	if r, n := t.RuneAt(cursor); n > 0 && !unicode.IsSpace(r) {
		if we := WordMove(t, fwd, 1, NextWordEnd); we.Anchor == cursor {
			fwd = we
		}
		if ws := WordMove(t, rev, 1, PrevWordStart); ws.Anchor == text.NextGraphemeBoundary(t, cursor) {
			rev = ws
		}
	}
	for {
		changed := false
		for fwd.Head < end {
			fwd = WordMove(t, fwd, 1, NextWordEnd)
			n1, ok1 := wordRuneBefore(t, fwd.Head)
			_, ok2 := wordRuneBefore(t, fwd.Head-n1)
			if !ok1 || !ok2 || n1 == 0 {
				continue
			}
			changed = true
			for {
				r, n := t.RuneAt(fwd.Anchor)
				if n == 0 || text.IsWordChar(r) {
					break
				}
				fwd.Anchor += n
			}
			words = append(words, fwd)
			if len(words) == limit {
				return words
			}
			break
		}
		for rev.Head > start {
			rev = WordMove(t, rev, 1, PrevWordStart)
			r1, n1 := t.RuneAt(rev.Head)
			r2, n2 := t.RuneAt(rev.Head + n1)
			if n1 == 0 || n2 == 0 || !text.IsWordChar(r1) || !text.IsWordChar(r2) {
				continue
			}
			changed = true
			for {
				r, n := t.RuneBefore(rev.Anchor)
				if n == 0 || text.IsWordChar(r) {
					break
				}
				rev.Anchor -= n
			}
			words = append(words, rev)
			if len(words) == limit {
				return words
			}
			break
		}
		if !changed {
			return words
		}
	}
}

// jumpToLabel shows a two-character label on each candidate and waits for
// one, as Helix's jump_to_label.
func (e *Editor) jumpToLabel(labels []text.Range, extend bool) {
	if len(labels) == 0 {
		return
	}
	t := e.text
	n := len(JumpLabelAlphabet)
	e.jumpLabels = e.jumpLabels[:0]
	for i, r := range labels {
		e.jumpLabels = append(e.jumpLabels,
			JumpLabel{r.From(), JumpLabelAlphabet[i/n : i/n+1]},
			JumpLabel{text.NextGraphemeBoundary(t, r.From()), JumpLabelAlphabet[i%n : i%n+1]})
	}
	sortLabels(e.jumpLabels)
	primary := e.sel.PrimaryRange()
	clear := func() { e.jumpLabels = nil }
	index := func(arg string) int {
		if utf8.RuneCountInString(arg) != 1 {
			return -1
		}
		return strings.Index(JumpLabelAlphabet, arg)
	}
	e.AwaitOr(func(arg string) {
		i := index(arg)
		if i < 0 || i*n > len(labels) {
			clear()
			return
		}
		outer := i * n
		e.AwaitOr(func(arg string) {
			clear()
			inner := index(arg)
			if inner < 0 || outer+inner >= len(labels) {
				return
			}
			r := labels[outer+inner]
			if extend {
				anchor := r.Anchor
				if r.Anchor < r.Head {
					anchor = min(r.Anchor, primary.From())
				} else {
					anchor = max(r.Anchor, primary.To())
				}
				r = text.Range{Anchor: anchor, Head: r.Head}
			} else if r.Head < r.Anchor {
				r = r.Flip()
			}
			e.SetSelection(text.Selection{Ranges: []text.Range{r}})
		}, clear)
	}, clear)
}

func sortLabels(ls []JumpLabel) {
	for i := 1; i < len(ls); i++ {
		for j := i; j > 0 && ls[j].Pos < ls[j-1].Pos; j-- {
			ls[j], ls[j-1] = ls[j-1], ls[j]
		}
	}
}
