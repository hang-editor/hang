package app

import (
	"context"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/syntax"
)

// inlineValueLines is how many lines above where the program stopped
// show the values of the variables they name.
const inlineValueLines = 30

// maxInlineValue is how long a value shown inline may be; longer ones are
// cut with an ellipsis.
const maxInlineValue = 40

// debugLocals carries the values of the variables of the frame the
// program stopped in, for showing inline.
type debugLocals struct {
	s      *debugSession
	stop   int
	values map[string]string
}

// fetchLocals asks for the variables of the frame s stopped in: those of
// its scopes that are not expensive to fetch (locals and arguments, not
// globals). A failure shows nothing inline.
func (m *Model) fetchLocals(s *debugSession) tea.Cmd {
	if !m.inlineValues {
		return nil
	}
	frame, stop := s.frame, s.stops
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), debugWait)
		defer cancel()
		scopes, err := s.client.Scopes(ctx, frame)
		if err != nil {
			return nil
		}
		values := map[string]string{}
		for _, sc := range scopes {
			if sc.Expensive || sc.VariablesReference == 0 {
				continue
			}
			vars, err := s.client.Variables(ctx, sc.VariablesReference)
			if err != nil {
				continue
			}
			for _, v := range vars {
				if _, ok := values[v.Name]; !ok && v.Value != "" {
					values[v.Name] = oneLine(v.Value)
				}
			}
		}
		return debugLocals{s, stop, values}
	}
}

func (m *Model) debugLocalsArrived(msg debugLocals) {
	if s := msg.s; s == m.debug && s.stopped && s.stops == msg.stop {
		s.locals = msg.values
	}
}

// inlineValueLabel is what line of w shows after its text while the
// program is stopped a few lines below it in the same file: the value of
// each variable of the stopped frame the line names, as VS Code shows
// them. Names in comments and strings do not count.
func (m *Model) inlineValueLabel(w *window, line int) string {
	s := m.debug
	if !m.inlineValues || s == nil || !s.stopped || len(s.locals) == 0 || line > s.stopLine ||
		line < s.stopLine-inlineValueLines || w.b.path == "" {
		return ""
	}
	if abs, err := filepath.Abs(w.b.path); err != nil || abs != s.stopPath {
		return ""
	}
	t := w.b.ed.Text()
	start, end := t.LineStart(line), t.LineStart(line+1)
	src := t.Slice(start, end)
	spans := w.b.hl.In(start, end)
	var parts []string
	seen := map[string]bool{}
	for i := 0; i < len(src); {
		r := rune(src[i])
		if !isIdentStart(r) {
			i++
			continue
		}
		j := i + 1
		for j < len(src) && isIdentPart(rune(src[j])) {
			j++
		}
		name := src[i:j]
		if v, ok := s.locals[name]; ok && !seen[name] && !inTextOrComment(spans, start+i) {
			seen[name] = true
			if len(v) > maxInlineValue {
				v = v[:maxInlineValue-1] + "…"
			}
			parts = append(parts, name+" = "+v)
		}
		i = j
	}
	return strings.Join(parts, ", ")
}

func isIdentStart(r rune) bool { return r == '_' || r < 128 && unicode.IsLetter(r) }
func isIdentPart(r rune) bool  { return isIdentStart(r) || r >= '0' && r <= '9' }

// inTextOrComment reports whether p is in a string or comment span.
func inTextOrComment(spans []syntax.Span, p int) bool {
	for _, sp := range spans {
		if sp.From <= p && p < sp.To {
			return sp.Class == syntax.String || sp.Class == syntax.Comment
		}
	}
	return false
}
