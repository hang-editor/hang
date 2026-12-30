package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/hang-editor/hang/internal/agent"
)

// agentForm asks the user to fill in an agent's form, such as Claude
// Code's questions with choices.
type agentForm struct {
	st    *agentState
	f     agent.Form
	reply chan formResult
}

// formResult are a form's answers; ok false means the user declined.
type formResult struct {
	answers map[string]any
	ok      bool
}

// agentQuestion queues the question of a form's field.
type agentQuestion struct {
	st *agentState
	q  question
}

// agentFormAnswered notes a form's answers in the transcript.
type agentFormAnswered struct {
	st      *agentState
	summary string
}

// Ask asks the user to fill in a form through the update loop.
func (h agentHost) Ask(ctx context.Context, f agent.Form) (map[string]any, bool) {
	reply := make(chan formResult, 1)
	select {
	case h.st.msgs <- agentForm{h.st, f, reply}:
	case <-ctx.Done():
		return nil, false
	case <-h.st.done:
		return nil, false
	}
	select {
	case r := <-reply:
		return r.answers, r.ok
	case <-ctx.Done():
		return nil, false
	case <-h.st.done:
		return nil, false
	}
}

// agentFormAsk asks a form's fields one after another, off the update
// loop, which shows each field's question as it comes.
func (m *Model) agentFormAsk(st *agentState, f agent.Form, reply chan formResult) {
	m.agentAppend(st, "\n? "+oneLine(f.Message)+": waiting for your answers", "tool")
	go func() {
		answers, summary, ok := askForm(st, f)
		reply <- formResult{answers, ok}
		if !ok {
			summary = "declined"
		}
		select {
		case st.msgs <- agentFormAnswered{st, summary}:
		case <-st.done:
		}
	}()
}

// askForm asks the fields of a form in order. A choice followed by a
// text field (Claude Code's "Other" box) offers "Other…", which asks for
// that text; picking an option skips it. Closing a question declines the
// whole form.
func askForm(st *agentState, f agent.Form) (map[string]any, string, bool) {
	answers := map[string]any{}
	var said []string
	ask := func(q question) (askAnswer, bool) {
		ch := make(chan askAnswer, 1)
		q.answers, q.agent = ch, st
		select {
		case st.msgs <- agentQuestion{st, q}:
		case <-st.done:
			return askAnswer{}, false
		}
		select {
		case a := <-ch:
			return a, !a.closed
		case <-st.done:
			return askAnswer{}, false
		}
	}
	// askText asks for a typed answer to fd, its question titled title.
	askText := func(fd agent.Field, title, about string) (any, bool) {
		note := "type your answer, enter"
		if !fd.Required {
			note += "; enter alone skips"
		}
		for {
			a, ok := ask(question{title: title + " (" + note + ")", about: about, freeText: true})
			if !ok {
				return nil, false
			}
			if a.text == "" {
				if fd.Required {
					note = "an answer is needed"
					continue
				}
				return nil, true
			}
			switch fd.Kind {
			case "number":
				n, err := strconv.ParseFloat(a.text, 64)
				if err != nil {
					note = a.text + " is no number"
					continue
				}
				return n, true
			case "integer":
				n, err := strconv.ParseInt(a.text, 10, 64)
				if err != nil {
					note = a.text + " is no whole number"
					continue
				}
				return n, true
			}
			return a.text, true
		}
	}
	for i := 0; i < len(f.Fields); i++ {
		fd := f.Fields[i]
		about := fd.Description
		if about == "" {
			about = f.Message
		}
		title := st.sess.Agent + " asks"
		if fd.Title != "" && fd.Title != fd.Key {
			title += " (" + fd.Title + ")"
		}
		title += ": " + oneLine(about)
		label := fd.Title
		var shown []string
		switch fd.Kind {
		case "choice", "choices", "bool":
			opts := fd.Options
			if fd.Kind == "bool" {
				opts = []agent.Choice{{Value: "true", Title: "Yes"}, {Value: "false", Title: "No"}}
			}
			q := question{title: title, about: about, checkable: fd.Kind == "choices"}
			for _, o := range opts {
				q.actions = append(q.actions, o.Title)
				q.notes = append(q.notes, o.Description)
			}
			other := fd.Kind != "bool" && i+1 < len(f.Fields) && f.Fields[i+1].Kind == "text"
			otherAt := -1
			if other {
				otherAt = len(q.actions)
				q.actions = append(q.actions, "Other…")
				q.notes = append(q.notes, "Type your own answer next.")
			}
			if fd.Kind != "choices" && !fd.Required {
				q.actions = append(q.actions, "Skip")
				q.notes = append(q.notes, "")
			}
			if q.checkable {
				q.title += " (tab checks, enter answers)"
			}
			a, ok := ask(q)
			if !ok {
				return nil, "", false
			}
			typed := false
			switch {
			case fd.Kind == "choices":
				var vals []string
				for _, c := range a.checked {
					switch {
					case c == otherAt:
						typed = true
					case c < len(opts):
						vals = append(vals, opts[c].Value)
						shown = append(shown, opts[c].Title)
					}
				}
				if len(vals) > 0 {
					answers[fd.Key] = vals
				}
			case a.choice >= 0 && a.choice == otherAt:
				typed = true
			case a.choice >= 0 && a.choice < len(opts):
				if fd.Kind == "bool" {
					answers[fd.Key] = opts[a.choice].Value == "true"
				} else {
					answers[fd.Key] = opts[a.choice].Value
				}
				shown = append(shown, opts[a.choice].Title)
			}
			if other {
				i++ // the text field after it is its other answer
				if typed {
					v, ok := askText(f.Fields[i], title, about)
					if !ok {
						return nil, "", false
					}
					if s, _ := v.(string); s != "" {
						answers[f.Fields[i].Key] = s
						shown = append(shown, s)
					}
				}
			}
		default:
			v, ok := askText(fd, title, about)
			if !ok {
				return nil, "", false
			}
			if v != nil {
				answers[fd.Key] = v
				shown = append(shown, toText(v))
			}
		}
		answer := "skipped"
		if len(shown) > 0 {
			answer = strings.Join(shown, ", ")
		}
		if label == "" {
			label = fd.Key
		}
		said = append(said, label+": "+answer)
	}
	return answers, strings.Join(said, "; "), true
}

// toText is a typed answer as it was typed.
func toText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case int64:
		return strconv.FormatInt(v, 10)
	}
	return ""
}
