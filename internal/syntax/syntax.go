// Package syntax colors text. Its spans are byte ranges with a Class that
// themes map to styles, whichever provider found them: Chroma now, LSP
// semantic tokens later.
package syntax

import (
	"embed"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/hang-editor/hang/internal/text"
)

// Class is what a span of text is, as far as colors go.
type Class uint8

const (
	None Class = iota
	Keyword
	Type
	Function
	Variable
	Constant
	String
	Escape
	Number
	Comment
	Operator
	Punctuation
	Attribute
	Namespace
	Tag
	Invalid
	// NumClasses counts the classes, for tables indexed by Class.
	NumClasses
)

var classNames = [...]string{"none", "keyword", "type", "function", "variable", "constant", "string",
	"escape", "number", "comment", "operator", "punctuation", "attribute", "namespace", "tag", "invalid"}

func (c Class) String() string { return classNames[c] }

// ClassNamed is the class with a name, as String gives it; "" is None.
func ClassNamed(name string) (Class, bool) {
	if name == "" {
		return None, true
	}
	for i, n := range classNames {
		if n == name {
			return Class(i), true
		}
	}
	return None, false
}

// ClassNames are the classes' names, None's left out.
func ClassNames() []string { return classNames[1:] }

// Span colors the bytes From up to To.
type Span struct {
	From, To int
	Class    Class
}

// Highlights are the spans for one version of a document: sorted, not
// overlapping, without None spans.
type Highlights struct {
	Version int
	Spans   []Span
}

// In returns the spans that overlap [from, to).
func (h Highlights) In(from, to int) []Span {
	i := sort.Search(len(h.Spans), func(i int) bool { return h.Spans[i].To > from })
	j := i
	for j < len(h.Spans) && h.Spans[j].From < to {
		j++
	}
	return h.Spans[i:j]
}

// Map moves the spans through changes made since they were computed, for
// the frames until a new result arrives. Text inserted inside a span takes
// its class; a span that was deleted disappears.
func (h Highlights) Map(c text.ChangeSet, version int) Highlights {
	out := make([]Span, 0, len(h.Spans))
	m := c.Mapper() // the spans are sorted, so one pass maps them all
	for _, s := range h.Spans {
		from := m.Map(s.From, text.After)
		to := m.Map(s.To, text.Before)
		if from < to {
			out = append(out, Span{from, to, s.Class})
		}
	}
	return Highlights{Version: version, Spans: out}
}

//go:embed lexers/*.xml
var lexerFiles embed.FS

func init() {
	entries, err := lexerFiles.ReadDir("lexers")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		lexers.Register(chroma.MustNewXMLLexer(lexerFiles, "lexers/"+e.Name()))
	}
}

// sniffBytes is how much of a text Lexer reads to tell its language: a
// file's first lines tell it, and some of Chroma's analysers take time
// that grows with the square of what they read (a log of 20 MB took
// more than a minute to open).
const sniffBytes = 16 << 10

// Lexer chooses a Chroma lexer by file name, then by content. It returns
// nil for plain text.
func Lexer(path, contents string) chroma.Lexer {
	if len(contents) > sniffBytes {
		contents = contents[:sniffBytes]
		if i := strings.LastIndexByte(contents, '\n'); i > 0 {
			contents = contents[:i+1]
		}
	}
	var l chroma.Lexer
	if path != "" {
		l = lexers.Match(filepath.Base(path))
	}
	if l == nil && looksLikeDiff(contents) {
		l = lexers.Get("diff") // Chroma's analysers do not recognize diffs
	}
	if l == nil && contents != "" {
		l = lexers.Analyse(contents)
	}
	if l == nil || l == lexers.Fallback || l.Config().Name == "plaintext" {
		return nil // nothing to color
	}
	return chroma.Coalesce(l)
}

// Lex colors src with a Chroma lexer.
func Lex(l chroma.Lexer, src string, version int) (Highlights, error) {
	return LexAt(l, src, 0, version)
}

// LexAt colors src, a part of a text starting at offset, as if it began
// the text: the spans are positions in the whole text.
func LexAt(l chroma.Lexer, src string, offset, version int) (Highlights, error) {
	h := Highlights{Version: version}
	it, err := l.Tokenise(nil, src)
	if err != nil {
		return h, err
	}
	pos := 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		end := min(pos+len(tok.Value), len(src))
		if c := classOf(tok.Type); c != None && pos < end {
			if n := len(h.Spans); n > 0 && h.Spans[n-1].To == offset+pos && h.Spans[n-1].Class == c {
				h.Spans[n-1].To = offset + end
			} else {
				h.Spans = append(h.Spans, Span{offset + pos, offset + end, c})
			}
		}
		pos = end
	}
	return h, nil
}

// classOf maps Chroma's token types to classes, most specific first.
func classOf(t chroma.TokenType) Class {
	switch {
	case t == chroma.KeywordConstant || t == chroma.NameConstant || t == chroma.NameBuiltinPseudo:
		return Constant
	case t == chroma.KeywordType || t == chroma.NameClass:
		return Type
	case t == chroma.KeywordNamespace:
		return Keyword
	case t.InCategory(chroma.Keyword):
		return Keyword
	case t == chroma.NameFunction || t == chroma.NameFunctionMagic || t == chroma.NameBuiltin:
		return Function
	case t == chroma.NameDecorator || t == chroma.NameAttribute:
		return Attribute
	case t == chroma.NameNamespace:
		return Namespace
	case t == chroma.NameTag:
		return Tag
	case t == chroma.NameVariable || t == chroma.NameVariableInstance || t == chroma.NameVariableGlobal:
		return Variable
	case t == chroma.LiteralStringEscape || t == chroma.LiteralStringInterpol:
		return Escape
	case t.InSubCategory(chroma.LiteralString):
		return String
	case t.InSubCategory(chroma.LiteralNumber):
		return Number
	case t.InCategory(chroma.Comment):
		return Comment
	case t.InCategory(chroma.Operator):
		return Operator
	case t == chroma.Punctuation:
		return Punctuation
	case t == chroma.Error:
		return Invalid
	}
	return None
}

// LexerFor chooses a Chroma lexer by language name or alias, as written
// after a markdown code fence; nil when there is none.
func LexerFor(lang string) chroma.Lexer {
	if lang == "" {
		return nil
	}
	l := lexers.Get(lang)
	if l == nil || l == lexers.Fallback {
		return nil
	}
	return chroma.Coalesce(l)
}

// LanguageNames lists the languages LexerFor knows, by name in lower
// case, sorted.
func LanguageNames() []string {
	names := lexers.Names(false)
	for i, n := range names {
		names[i] = strings.ToLower(n)
	}
	sort.Strings(names)
	return names
}

// Replace returns h with the spans in [from, to) taken from part, which
// colors that range of the same version.
func (h Highlights) Replace(from, to int, part Highlights) Highlights {
	var before, after []Span
	for _, s := range h.Spans {
		if s.From < from {
			before = append(before, Span{s.From, min(s.To, from), s.Class})
		}
		if s.To > to {
			after = append(after, Span{max(s.From, to), s.To, s.Class})
		}
	}
	out := make([]Span, 0, len(before)+len(part.Spans)+len(after))
	out = append(append(append(out, before...), part.Spans...), after...)
	return Highlights{Version: h.Version, Spans: out}
}

// diffStart matches the first line of a diff or patch: git diff, diff -u,
// svn diff, git format-patch and git log -p or git show.
var diffStart = regexp.MustCompile(`^(diff --git |diff -|--- |Index: |From [0-9a-f]{40} |commit [0-9a-f]{40})`)

// looksLikeDiff reports whether text without a file name is a diff.
func looksLikeDiff(contents string) bool {
	return diffStart.MatchString(contents)
}
