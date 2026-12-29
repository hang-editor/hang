package app

import (
	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
)

// askChoice is an action of a server's question.
type askChoice int

// ask queues a server's question (window/showMessageRequest); questions
// show one at a time, in a picker of their actions, when no other picker
// is open.
func (m *Model) ask(ev hlsp.Ask) {
	m.asks = append(m.asks, ev)
	m.showAsk()
}

func (m *Model) showAsk() {
	if m.picker != nil || len(m.asks) == 0 {
		return
	}
	ev := m.asks[0]
	text := ev.Client.Config.Name + ": " + oneLine(ev.Text)
	m.picker, m.pickerKind = picker.New(text), "ask"
	m.picker.Ordered = true
	items := make([]picker.Item, len(ev.Actions))
	for i, a := range ev.Actions {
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
	m.asks[0].Reply <- i
	m.asks = m.asks[1:]
	m.message = ""
}

// dropAsks forgets the questions of a server that ended, closing the
// shown one.
func (m *Model) dropAsks(c *hlsp.Client) {
	var keep []hlsp.Ask
	for i, a := range m.asks {
		if a.Client != c {
			keep = append(keep, a)
		} else if i == 0 && m.pickerKind == "ask" {
			m.picker = nil
		}
	}
	m.asks = keep
	m.showAsk()
}
