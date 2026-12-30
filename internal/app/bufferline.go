package app

import (
	"github.com/hang-editor/hang/internal/text"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// bufferlineShown reports whether the bufferline option draws the open
// buffers on the top row: "always", or "multiple" with more than one.
func (m *Model) bufferlineShown() bool {
	switch m.bufferline {
	case "always":
		return true
	case "multiple":
		return len(m.bufs) > 1
	}
	return false
}

// top is the first screen row of the windows and the tree.
func (m *Model) top() int {
	if m.bufferlineShown() {
		return 1
	}
	return 0
}

// bufferlineEntry is a buffer's place on the bufferline, in columns.
type bufferlineEntry struct {
	b        *buffer
	label    string
	from, to int
}

// bufferlineEntries lay out the bufferline: each buffer by its file name,
// as Helix's, with [+] when changed. When they do not fit, the first ones
// give way until the shown buffer does.
func (m *Model) bufferlineEntries() []bufferlineEntry {
	var es []bufferlineEntry
	x, current := 0, 0
	for _, b := range m.bufs {
		name := b.name()
		if b.path != "" && b.title == "" && b.term == nil && b.run == "" {
			name = filepath.Base(b.path)
		}
		if b.ed.Modified(b.saved) {
			name += "[+]"
		}
		label := " " + text.VisibleControls(name) + " "
		w := ansi.StringWidth(label)
		if b == m.b {
			current = len(es)
		}
		es = append(es, bufferlineEntry{b, label, x, x + w})
		x += w
	}
	for len(es) > 1 && current > 0 && es[current].to-es[0].from > m.width {
		shift := es[1].from
		es, current = es[1:], current-1
		for i := range es {
			es[i].from -= shift
			es[i].to -= shift
		}
	}
	return es
}

// renderBufferline draws the bufferline, the shown buffer highlighted.
func (m *Model) renderBufferline() string {
	var sb strings.Builder
	w := 0
	for _, e := range m.bufferlineEntries() {
		st := styleStatusInactive
		if e.b == m.b {
			st = styleStatus
		}
		label := ansi.Truncate(e.label, m.width-w, "…")
		sb.WriteString(st.Render(label))
		w += ansi.StringWidth(label)
		if w >= m.width {
			break
		}
	}
	if w < m.width {
		sb.WriteString(styleStatusInactive.Render(strings.Repeat(" ", m.width-w)))
	}
	return sb.String()
}

// bufferlineClick shows the buffer clicked on the bufferline.
func (m *Model) bufferlineClick(x int) {
	for _, e := range m.bufferlineEntries() {
		if x >= e.from && x < e.to {
			m.show(e.b)
			return
		}
	}
}
