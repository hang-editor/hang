package app

import (
	"github.com/hang-editor/hang/internal/agent"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/ui/picker"
)

// askChoice is an action of a question.
type askChoice int

// question is what a server (window/showMessageRequest) or an agent (for
// permission) asks; the answer is the chosen action's index, -1 for none.
type question struct {
	title   string
	actions []string
	reply   chan<- int
	client  *hlsp.Client      // the server asking, if one does
	agent   *agentState       // the agent asking, if one does
	perm    *agent.Permission // what the agent asks to do
}

// ask queues a server's question.
func (m *Model) ask(ev hlsp.Ask) {
	m.question(question{title: ev.Client.Config.Name + ": " + oneLine(ev.Text), actions: ev.Actions, reply: ev.Reply, client: ev.Client})
}

// question queues a question; questions show one at a time, in a picker
// of their actions, when no other picker is open.
func (m *Model) question(q question) {
	m.asks = append(m.asks, q)
	m.showAsk()
}

func (m *Model) showAsk() {
	if m.picker != nil || len(m.asks) == 0 {
		return
	}
	q := m.asks[0]
	text := q.title
	m.picker, m.pickerKind = picker.New(text), "ask"
	m.picker.Ordered = true
	items := make([]picker.Item, len(q.actions))
	for i, a := range q.actions {
		items[i] = picker.Item{Label: a, Value: askChoice(i)}
	}
	m.picker.SetItems(items)
	m.message = text // the title may be cut off
}

// answer replies to the shown question, -1 for no action.
func (m *Model) answer(i int) {
	if len(m.asks) == 0 {
		return
	}
	m.asks[0].reply <- i
	m.asks = m.asks[1:]
	m.message = ""
}

// dropAsks forgets the questions of a server that ended, closing the
// shown one.
func (m *Model) dropAsks(c *hlsp.Client) {
	m.dropQuestions(func(q question) bool { return q.client == c })
}

// dropQuestions forgets the questions drop picks, closing the shown one.
func (m *Model) dropQuestions(drop func(question) bool) {
	var keep []question
	for i, a := range m.asks {
		if !drop(a) {
			keep = append(keep, a)
		} else if i == 0 && m.pickerKind == "ask" {
			m.picker = nil
		}
	}
	m.asks = keep
	m.showAsk()
}
