package editor

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hang-editor/hang/internal/text"
)

// SearchRegister holds the last search pattern.
const SearchRegister = "/"

// Fail shows an error message.
func (e *Editor) Fail(msg string) { e.Message, e.IsError = msg, true }

// compileSearch builds a search regex the way Helix does: multi-line, and
// case-insensitive unless the pattern has an upper-case letter.
func compileSearch(pattern string) (*regexp.Regexp, error) {
	flags := "(?m)"
	if !HasUpper(pattern) {
		flags = "(?mi)"
	}
	return regexp.Compile(flags + UnicodePattern(pattern))
}

// HasUpper reports whether a regex pattern has an upper-case letter of
// its own, which makes a search case-sensitive: escapes such as \S, \W
// or \p{Lu} do not count.
func HasUpper(pattern string) bool {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\\' {
			i++
			if i < len(pattern) && (pattern[i] == 'p' || pattern[i] == 'P') && i+1 < len(pattern) && pattern[i+1] == '{' {
				if end := strings.IndexByte(pattern[i:], '}'); end >= 0 {
					i += end
				}
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(pattern[i:])
		if unicode.IsUpper(r) {
			return true
		}
		i += size - 1
	}
	return false
}

// Go's regexp cannot start a search at an offset while still seeing the
// text before it, as Helix's can. Searches therefore run over the whole
// text and pick matches by position, and matching inside a selection runs
// on the selected text alone, so `^` and `\b` see its start as the start
// of the text. This differs from Helix only for such anchors at a
// selection's edge.

// search selects the next match of re after (or before) the primary
// selection, wrapping around the document.
// nextMatch is the first match of re in s that starts at start or after,
// or nil. It reads from from, the start of start's line, where ^ and \b
// see what they would in the whole text, and only as far as it must:
// the matches in batches growing eightfold, not all of a large file.
func nextMatch(re *regexp.Regexp, s string, from, start int) []int {
	sub := s[from:]
	for n := 8; ; n *= 8 {
		ms := re.FindAllStringIndex(sub, n)
		for _, m := range ms {
			if m[0]+from >= start {
				return []int{m[0] + from, m[1] + from}
			}
		}
		if len(ms) < n {
			return nil
		}
	}
}

// prevMatch is the last match of re in s, the text of t, that ends at
// start or before, or nil. It looks in windows reaching further back
// each time, each from the start of a line, where ^ and \b see what
// they would in the whole text, and reads each only until a match
// starts after start.
func prevMatch(re *regexp.Regexp, t text.Rope, s string, start int) []int {
	for w := 4096; ; w *= 8 {
		from := 0
		if start > w {
			from = t.LineStart(t.ByteToLine(start - w))
		}
		var found []int
		for n := 8; ; n *= 8 {
			ms := re.FindAllStringIndex(s[from:], n)
			done := len(ms) < n
			found = nil
			for _, m := range ms {
				if m[0]+from > start {
					done = true
					break
				}
				if m[1]+from <= start {
					found = m
				}
			}
			if done {
				break
			}
		}
		if found != nil {
			return []int{found[0] + from, found[1] + from}
		}
		if from == 0 {
			return nil
		}
	}
}

func (e *Editor) search(re *regexp.Regexp, forward, extend bool) {
	t := e.text
	primary := e.sel.PrimaryRange()
	s := t.String()
	var found []int
	if forward {
		start := text.EnsureGraphemeBoundaryNext(t, primary.To())
		found = nextMatch(re, s, t.LineStart(t.ByteToLine(start)), start)
		if found == nil {
			if found = re.FindStringIndex(s); found != nil {
				e.Message = "Wrapped around document"
			}
		}
	} else {
		start := text.EnsureGraphemeBoundaryPrev(t, primary.From())
		found = prevMatch(re, t, s, start)
		if found == nil {
			// The last match of the text, read back from its end.
			if found = prevMatch(re, t, s, len(s)); found != nil && found[0] < start {
				found = nil // the one around the cursor is no other
			}
			if found != nil {
				e.Message = "Wrapped around document"
			}
		}
	}
	if found == nil {
		e.Fail("No more matches")
		return
	}
	if found[1] == 0 {
		return // an empty match at the very start makes no sense
	}
	e.PushJump()
	r := text.Range{Anchor: found[0], Head: found[1]}.WithDirection(primary.Forward())
	sel := text.Selection{Ranges: append([]text.Range(nil), e.sel.Ranges...), Primary: e.sel.Primary}
	if extend {
		sel.Ranges = append(sel.Ranges, r)
		sel.Primary = len(sel.Ranges) - 1
	} else {
		sel.Ranges[sel.Primary] = r
	}
	e.SetSelection(sel.Normalize())
}

// searchFromRegister repeats the search in a register count times.
func (e *Editor) searchFromRegister(c Ctx, forward, extend bool) {
	reg := c.Register
	if reg == "" {
		reg = SearchRegister
	}
	values := e.Register(reg)
	if len(values) == 0 {
		return
	}
	re, err := compileSearch(values[0])
	if err != nil {
		e.Fail(RegexError(values[0], err))
		return
	}
	for i := 0; i < c.Count; i++ {
		e.search(re, forward, extend)
	}
}

func searchPrompt(label string, forward bool) func(e *Editor, c Ctx) {
	return func(e *Editor, c Ctx) {
		extend := e.Mode().Name == "select"
		e.OpenPrompt(label, func(e *Editor, input string) {
			if input == "" {
				return
			}
			re, err := compileSearch(input)
			if err != nil {
				e.Fail(RegexError(input, err))
				return
			}
			reg := c.Register
			if reg == "" {
				reg = SearchRegister
			}
			e.SetRegister(reg, []string{input})
			e.search(re, forward, extend)
		})
	}
}

// regexPrompt asks for a regex and runs f with it.
func regexPrompt(label string, f func(e *Editor, re *regexp.Regexp)) func(e *Editor, c Ctx) {
	return func(e *Editor, c Ctx) {
		e.OpenPrompt(label, func(e *Editor, input string) {
			if input == "" {
				return
			}
			re, err := compileSearch(input)
			if err != nil {
				e.Fail(RegexError(input, err))
				return
			}
			// As in Helix, the pattern becomes the search pattern too, so n
			// finds the next one.
			reg := c.Register
			if reg == "" {
				reg = SearchRegister
			}
			e.SetRegister(reg, []string{input})
			f(e, re)
		})
	}
}

// selectOnMatches selects every match inside the selections.
func selectOnMatches(t text.Rope, sel text.Selection, re *regexp.Regexp) (text.Selection, bool) {
	var out []text.Range
	for _, r := range sel.Ranges {
		frag := r.Fragment(t)
		for _, m := range re.FindAllStringIndex(frag, -1) {
			nr := text.Range{Anchor: r.From() + m[0], Head: r.From() + m[1]}
			// Anchors such as `$` can match just outside the selection.
			if nr != text.Point(r.To()) {
				out = append(out, nr)
			}
		}
	}
	if len(out) == 0 {
		return sel, false
	}
	return text.Selection{Ranges: out}.Normalize(), true
}

// splitOnMatches splits the selections at every match, dropping the
// matched text.
func splitOnMatches(t text.Rope, sel text.Selection, re *regexp.Regexp) text.Selection {
	var out []text.Range
	for _, r := range sel.Ranges {
		if r.IsEmpty() {
			out = append(out, r)
			continue
		}
		start := r.From()
		for _, m := range re.FindAllStringIndex(r.Fragment(t), -1) {
			out = append(out, text.Range{Anchor: start, Head: r.From() + m[0]})
			start = r.From() + m[1]
		}
		if start < r.To() {
			out = append(out, text.Range{Anchor: start, Head: r.To()})
		}
	}
	return text.Selection{Ranges: out}.Normalize()
}

// splitOnNewline splits the selections into their lines, without the line
// breaks.
func splitOnNewline(t text.Rope, sel text.Selection) text.Selection {
	var out []text.Range
	for _, r := range sel.Ranges {
		if r.IsEmpty() {
			out = append(out, r)
			continue
		}
		start := r.From()
		frag := r.Fragment(t)
		for {
			i := strings.IndexByte(frag[start-r.From():], '\n')
			if i < 0 {
				break
			}
			lineEnd := start + i
			end := lineEnd
			if end > start && t.Slice(end-1, end) == "\r" {
				end--
			}
			out = append(out, text.Range{Anchor: start, Head: end})
			start = lineEnd + 1
		}
		if start < r.To() {
			out = append(out, text.Range{Anchor: start, Head: r.To()})
		}
	}
	return text.Selection{Ranges: out}.Normalize()
}

// isWordAt reports whether a word starts (or ends) at pos, for `*`.
func isWordStart(t text.Rope, pos int) bool {
	c, n := t.RuneAt(pos)
	if n == 0 || !text.IsWordChar(c) {
		return false
	}
	p, m := t.RuneBefore(pos)
	return m == 0 || !text.IsWordChar(p)
}

func isWordEnd(t text.Rope, pos int) bool {
	p, m := t.RuneBefore(pos)
	if m == 0 || !text.IsWordChar(p) {
		return false
	}
	c, n := t.RuneAt(pos)
	return n == 0 || !text.IsWordChar(c)
}

// asciiWord reports whether r is a letter, digit or _ of ASCII, a word
// character for Go's \b.
func asciiWord(r rune, _ int) bool {
	return r < 0x80 && (r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r))
}

func searchSelection(wordBounds bool) func(e *Editor, c Ctx) {
	return func(e *Editor, c Ctx) {
		t := e.text
		seen := map[string]bool{}
		var parts []string
		for _, r := range e.sel.Ranges {
			p := regexp.QuoteMeta(r.Fragment(t))
			// Go's \b sees only ASCII letters: beside another one it would
			// never match, so the word is searched without it.
			if wordBounds && isWordStart(t, r.From()) && asciiWord(t.RuneAt(r.From())) {
				p = `\b` + p
			}
			if wordBounds && isWordEnd(t, r.To()) && asciiWord(t.RuneBefore(r.To())) {
				p += `\b`
			}
			if !seen[p] {
				seen[p] = true
				parts = append(parts, p)
			}
		}
		sort.Strings(parts) // Helix's order comes from a hash set; any order matches the same
		reg := c.Register
		if reg == "" {
			reg = SearchRegister
		}
		pattern := strings.Join(parts, "|")
		e.SetRegister(reg, []string{pattern})
		e.Message = "register '" + reg + "' set to '" + pattern + "'"
	}
}

// Search commands.
var (
	Search                    = &Action{Name: "search", Help: "Search for regex pattern", Run: searchPrompt("search:", true)}
	RSearch                   = &Action{Name: "rsearch", Help: "Reverse search for regex pattern", Run: searchPrompt("reverse-search:", false)}
	SearchNext                = &Action{Name: "search-next", Help: "Select next search match", Run: func(e *Editor, c Ctx) { e.searchFromRegister(c, true, false) }}
	SearchPrev                = &Action{Name: "search-prev", Help: "Select previous search match", Run: func(e *Editor, c Ctx) { e.searchFromRegister(c, false, false) }}
	ExtendSearchNext          = &Action{Name: "extend-search-next", Help: "Add next search match to selection", Run: func(e *Editor, c Ctx) { e.searchFromRegister(c, true, true) }}
	ExtendSearchPrev          = &Action{Name: "extend-search-prev", Help: "Add previous search match to selection", Run: func(e *Editor, c Ctx) { e.searchFromRegister(c, false, true) }}
	SearchSelection           = &Action{Name: "search-selection", Help: "Use current selection as search pattern", Run: searchSelection(false)}
	SearchSelectionWordBounds = &Action{Name: "search-selection-detect-word-boundaries", Help: "Use current selection as the search pattern, automatically wrapping with `\\b` on word boundaries", Run: searchSelection(true)}

	SelectRegex = &Action{Name: "select-regex", Help: "Select all regex matches inside selections", Run: regexPrompt("select:", func(e *Editor, re *regexp.Regexp) {
		if sel, ok := selectOnMatches(e.text, e.sel, re); ok {
			e.SetSelection(sel)
		}
	})}
	SplitSelection = &Action{Name: "split-selection", Help: "Split selections on regex matches", Run: regexPrompt("split:", func(e *Editor, re *regexp.Regexp) {
		e.SetSelection(splitOnMatches(e.text, e.sel, re))
	})}
	SplitSelectionOnNewline = &Action{Name: "split-selection-on-newline", Help: "Split selection on newlines", Run: func(e *Editor, c Ctx) {
		e.SetSelection(splitOnNewline(e.text, e.sel))
	}}
)
