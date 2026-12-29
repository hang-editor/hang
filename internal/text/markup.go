package text

import (
	"fmt"
	"sort"
	"strings"
)

// ParseMarkup reads text with selections written in Helix's test notation:
// "#[" and "]#" around the primary range, "#(" and ")#" around the others,
// and "|" next to the end where the head is. "#[one|]# two" selects "one"
// with the head after it; "#[|one]# two" has the head before it.
func ParseMarkup(s string) (string, Selection, error) {
	var b strings.Builder
	var sel Selection
	inRange, primary := false, false
	start, head := 0, -1
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case !inRange && (strings.HasPrefix(rest, "#[") || strings.HasPrefix(rest, "#(")):
			inRange, primary = true, rest[1] == '['
			start, head = b.Len(), -1
			i += 2
			if strings.HasPrefix(s[i:], "|") {
				head = start
				i++
			}
		case inRange && strings.HasPrefix(rest, "|]#") || inRange && strings.HasPrefix(rest, "|)#"):
			head = b.Len()
			i++
		case inRange && (strings.HasPrefix(rest, "]#") || strings.HasPrefix(rest, ")#")):
			if (rest[0] == ']') != primary {
				return "", Selection{}, fmt.Errorf("mismatched range markers at %d in %q", i, s)
			}
			end := b.Len()
			r := Range{start, end}
			if head == start && end > start {
				r = Range{end, start}
			} else if head < 0 {
				return "", Selection{}, fmt.Errorf("range ending at %d has no head marker in %q", i, s)
			}
			if primary {
				sel.Primary = len(sel.Ranges)
			}
			sel.Ranges = append(sel.Ranges, r)
			inRange = false
			i += 2
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	if inRange {
		return "", Selection{}, fmt.Errorf("unterminated range in %q", s)
	}
	if len(sel.Ranges) == 0 {
		return "", Selection{}, fmt.Errorf("no selection in %q", s)
	}
	return b.String(), sel, nil
}

// MustParseMarkup is ParseMarkup for tests and fixed strings.
func MustParseMarkup(s string) (string, Selection) {
	t, sel, err := ParseMarkup(s)
	if err != nil {
		panic(err)
	}
	return t, sel
}

// FormatMarkup writes text and selection in the notation ParseMarkup reads.
func FormatMarkup(t string, sel Selection) string {
	type mark struct {
		pos   int
		order int // closers before openers at the same position
		text  string
	}
	var marks []mark
	for i, r := range sel.Ranges {
		open, close := "#(", ")#"
		if i == sel.Primary {
			open, close = "#[", "]#"
		}
		switch {
		case r.IsEmpty():
			marks = append(marks, mark{r.From(), 1, open + "|" + close})
		case r.Forward():
			marks = append(marks, mark{r.From(), 1, open}, mark{r.To(), 0, "|" + close})
		default:
			marks = append(marks, mark{r.From(), 1, open + "|"}, mark{r.To(), 0, close})
		}
	}
	sort.SliceStable(marks, func(i, j int) bool {
		if marks[i].pos != marks[j].pos {
			return marks[i].pos < marks[j].pos
		}
		return marks[i].order < marks[j].order
	})
	var b strings.Builder
	pos := 0
	for _, m := range marks {
		b.WriteString(t[pos:m.pos])
		b.WriteString(m.text)
		pos = m.pos
	}
	b.WriteString(t[pos:])
	return b.String()
}
