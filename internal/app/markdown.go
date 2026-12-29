package app

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"

	"code.knabel.dev/zirric-lang/hang/internal/syntax"
)

var (
	styleMdHeading = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7aa2f7"))
	styleMdBold    = lipgloss.NewStyle().Bold(true)
	styleMdItalic  = lipgloss.NewStyle().Italic(true)
	styleMdCode    = lipgloss.NewStyle().Foreground(lipgloss.Color("#e0af68"))
	styleMdLink    = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("#7dcfff"))
	styleMdQuote   = lipgloss.NewStyle().Foreground(lipgloss.Color("#565f89"))
)

// renderMarkdown draws the markdown language servers send (hover and
// documentation) as styled lines: fenced code highlighted by its
// language, headings, emphasis, inline code, links, lists, quotes and
// rules. Lines of a paragraph are joined, to be wrapped to the box.
func renderMarkdown(s string, width int) []string {
	var out []string
	var para []string
	flush := func() {
		if len(para) > 0 {
			out = append(out, inlineMarkdown(strings.Join(para, " ")))
			para = nil
		}
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(s), "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		trimmed := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			flush()
			fence := trimmed[:3]
			lang := strings.TrimSpace(strings.TrimLeft(trimmed, fence[:1]))
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence); i++ {
				code = append(code, lines[i])
			}
			out = append(out, highlightCode(strings.Join(code, "\n"), lang)...)
		case trimmed == "":
			flush()
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
		case strings.HasPrefix(trimmed, "#"):
			flush()
			out = append(out, styleMdHeading.Render(inlineMarkdown(strings.TrimSpace(strings.TrimLeft(trimmed, "#")))))
		case isRule(trimmed):
			flush()
			out = append(out, styleMdQuote.Render(strings.Repeat("─", max(min(width, 40), 3))))
		case strings.HasPrefix(trimmed, "> ") || trimmed == ">":
			flush()
			out = append(out, styleMdQuote.Render("│ ")+inlineMarkdown(strings.TrimPrefix(strings.TrimPrefix(trimmed, ">"), " ")))
		case isBullet(trimmed):
			flush()
			indent := strings.Repeat(" ", len(l)-len(strings.TrimLeft(l, " ")))
			out = append(out, indent+"• "+inlineMarkdown(trimmed[2:]))
		case strings.HasSuffix(l, "  ") || strings.HasSuffix(l, "\\"): // a hard line break
			para = append(para, strings.TrimSuffix(strings.TrimRight(l, " "), "\\"))
			flush()
		default:
			para = append(para, trimmed)
		}
	}
	flush()
	return out
}

func isBullet(s string) bool {
	return len(s) > 2 && (s[0] == '-' || s[0] == '*' || s[0] == '+') && s[1] == ' '
}

func isRule(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	return strings.Trim(s, string(c)+" ") == ""
}

// highlightCode colors code with the lexer of its language, or plainly.
func highlightCode(code, lang string) []string {
	l := syntax.LexerFor(lang)
	if l == nil {
		var out []string
		for _, line := range strings.Split(code, "\n") {
			out = append(out, styleHoverCode.Render(line))
		}
		return out
	}
	h, err := syntax.Lex(l, code, 0)
	if err != nil {
		return strings.Split(code, "\n")
	}
	var b strings.Builder
	pos := 0
	for _, sp := range h.Spans {
		b.WriteString(code[pos:sp.From])
		b.WriteString(cellStyles[layerPlain][sp.Class].UnsetBackground().Render(code[sp.From:sp.To]))
		pos = sp.To
	}
	b.WriteString(code[pos:])
	// Styles end at line breaks, so each line stands alone.
	return strings.Split(b.String(), "\n")
}

// inlineMarkdown styles **bold**, *italic*, `code` and [links](url), and
// drops backslash escapes. An underscore inside a word is just text.
func inlineMarkdown(s string) string {
	var b, run strings.Builder
	var bold, italic bool
	rs := []rune(s)
	emit := func() {
		if run.Len() == 0 {
			return
		}
		st := lipgloss.NewStyle()
		switch {
		case bold && italic:
			st = styleMdBold.Italic(true)
		case bold:
			st = styleMdBold
		case italic:
			st = styleMdItalic
		}
		if bold || italic {
			b.WriteString(st.Render(run.String()))
		} else {
			b.WriteString(run.String())
		}
		run.Reset()
	}
	wordAt := func(i int) bool { return i >= 0 && i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsDigit(rs[i])) }
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == '\\' && i+1 < len(rs) && unicode.IsPunct(rs[i+1]) || c == '\\' && i+1 < len(rs) && unicode.IsSymbol(rs[i+1]):
			i++
			run.WriteRune(rs[i])
		case c == '`':
			j := i + 1
			for j < len(rs) && rs[j] != '`' {
				j++
			}
			if j == len(rs) {
				run.WriteRune(c)
				continue
			}
			emit()
			b.WriteString(styleMdCode.Render(string(rs[i+1 : j])))
			i = j
		case (c == '*' || c == '_') && i+1 < len(rs) && rs[i+1] == c:
			if c == '_' && (wordAt(i-1) || wordAt(i+2)) && !(bold && !wordAt(i+2)) {
				run.WriteString("__")
				i++
				continue
			}
			emit()
			bold = !bold
			i++
		case c == '*' || c == '_':
			opening := !italic
			if c == '_' && (opening && wordAt(i-1) || !opening && wordAt(i+1)) {
				run.WriteRune(c)
				continue
			}
			if c == '*' && opening && (i+1 == len(rs) || unicode.IsSpace(rs[i+1])) {
				run.WriteRune(c) // a lone star, as in "a * b"
				continue
			}
			emit()
			italic = !italic
		case c == '[':
			close := indexRune(rs, ']', i+1)
			if close < 0 || close+1 >= len(rs) || rs[close+1] != '(' {
				run.WriteRune(c)
				continue
			}
			end := indexRune(rs, ')', close+2)
			if end < 0 {
				run.WriteRune(c)
				continue
			}
			emit()
			b.WriteString(styleMdLink.Render(inlinePlain(string(rs[i+1 : close]))))
			i = end
		default:
			run.WriteRune(c)
		}
	}
	emit()
	return b.String()
}

// inlinePlain is the text of inline markdown without its markers.
func inlinePlain(s string) string {
	return strings.NewReplacer("**", "", "`", "", "\\", "").Replace(s)
}

func indexRune(rs []rune, r rune, from int) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == r {
			return i
		}
	}
	return -1
}
