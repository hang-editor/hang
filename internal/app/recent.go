package app

import (
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/hang-editor/hang/internal/ui/picker"
)

// maxRecent is how many recently used files the picker lists.
const maxRecent = 200

// recentItem is a file of the recent file picker, with the line its
// cursor was left on.
type recentItem struct {
	path string
	line int
}

// recentFilePicker lists the files hang remembers a cursor position for
// (positions.go), the most recently used first, the files open now
// included and the one shown left out; files that are gone are skipped.
// An open file was used when a window last left it, or now while one
// shows it.
func (m *Model) recentFilePicker() {
	if m.positionsFile() == "" {
		m.fail("hang remembers no files here: it has no state folder")
		return
	}
	shown := map[*buffer]bool{}
	for _, w := range m.windows() {
		shown[w.b] = true
	}
	for _, b := range m.bufs {
		if b == m.b || b.path == "" || !shown[b] && b.leftAt.IsZero() {
			continue
		}
		m.rememberPosition(b)
		if abs, err := filepath.Abs(b.path); err == nil && !shown[b] {
			p := m.positions[abs]
			p.Used = b.leftAt
			m.positions[abs] = p
		}
	}
	all := loadPositions(m.positionsFile())
	for f, p := range m.positions {
		if q, ok := all[f]; !ok || p.Used.After(q.Used) {
			all[f] = p
		}
	}
	current := ""
	if m.b.path != "" {
		current, _ = filepath.Abs(m.b.path)
	}
	type used struct {
		path string
		at   time.Time
		line int
	}
	files := make([]used, 0, len(all))
	for f, p := range all {
		if f != current {
			files = append(files, used{f, p.Used, p.Line})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.After(files[j].at) })
	items := make([]picker.Item, 0, min(len(files), maxRecent))
	for _, f := range files {
		if len(items) == maxRecent {
			break
		}
		if st, err := os.Stat(f.path); err != nil || st.IsDir() {
			continue
		}
		items = append(items, picker.Item{Label: displayPath(f.path), Value: recentItem{f.path, f.line}})
	}
	m.picker, m.pickerKind = picker.New("Recent files"), "recent"
	m.picker.Ordered = true
	m.picker.SetItems(items)
}
