package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// maxSessions is how many working directories' sessions are kept.
const maxSessions = 100

// session is what was open when hang last quit in a working directory:
// the files in buffer order and the one shown.
type session struct {
	Files   []string  `json:"files"`
	Current int       `json:"current"`
	Used    time.Time `json:"used"`
	// Layout is the windows, Focus the focused one's place among them,
	// top left to bottom right.
	Layout *layoutNode `json:"layout,omitempty"`
	Focus  int         `json:"focus,omitempty"`
}

// layoutNode is a part of the layout in a session: a window on a file of
// the session, by its index, or splits.
type layoutNode struct {
	File     int          `json:"file"`
	Vertical bool         `json:"vertical,omitempty"`
	Size     int          `json:"size,omitempty"`
	Children []layoutNode `json:"children,omitempty"`
}

// saveLayout describes n for a session whose files are index; a window on
// a buffer without a file shows the session's current file.
func saveLayout(n *node, index map[*buffer]int, current int) layoutNode {
	if n.win != nil {
		f, ok := index[n.win.b]
		if !ok {
			f = current
		}
		return layoutNode{File: f, Size: n.size}
	}
	out := layoutNode{Vertical: n.vertical, Size: n.size}
	for _, c := range n.children {
		out.Children = append(out.Children, saveLayout(c, index, current))
	}
	return out
}

// restoreLayout builds the session's windows on its files, opened in bufs
// (nil for a file that is gone, whose windows show fallback instead), and
// focuses the one focused then.
func (m *Model) restoreLayout(s session, fallback *buffer) {
	old := m.win.b
	var build func(l layoutNode, parent *node) *node
	build = func(l layoutNode, parent *node) *node {
		n := &node{parent: parent, size: l.Size, vertical: l.Vertical}
		if len(l.Children) == 0 {
			b := fallback
			if l.File >= 0 && l.File < len(s.Files) {
				if ob := m.bufferOf(s.Files[l.File]); ob != nil {
					b = ob
				}
			}
			n.win = m.newWindow(b)
			return n
		}
		for _, c := range l.Children {
			n.children = append(n.children, build(c, n))
		}
		return n
	}
	m.root = build(*s.Layout, nil)
	ws := m.windows()
	m.layout()
	m.focus(ws[min(max(s.Focus, 0), len(ws)-1)])
	m.dropScratch(old)
}

// sessionsFile is where sessions are kept, "" without a state folder.
func (m *Model) sessionsFile() string {
	if m.opts.StateDir == "" {
		return ""
	}
	return filepath.Join(m.opts.StateDir, "sessions.json")
}

func loadSessions(path string) map[string]session {
	out := map[string]session{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

// saveSession remembers the open files for the working directory, at
// exit. Buffers without a file (scratch, terminals, output) are left out,
// and so is a session without files, which keeps the one before.
func (m *Model) saveSession() error {
	path := m.sessionsFile()
	if path == "" {
		return nil
	}
	wd, err := filepath.Abs(".")
	if err != nil {
		return err
	}
	var s session
	index := map[*buffer]int{}
	for _, b := range m.bufs {
		if b.path == "" || b.term != nil || b.run != "" || b.title != "" {
			continue
		}
		abs, err := filepath.Abs(b.path)
		if err != nil {
			continue
		}
		if b == m.b {
			s.Current = len(s.Files)
		}
		index[b] = len(s.Files)
		s.Files = append(s.Files, abs)
	}
	if len(s.Files) == 0 {
		return nil
	}
	s.Used = time.Now()
	layout := saveLayout(m.root, index, s.Current)
	s.Layout = &layout
	for i, w := range m.windows() {
		if w == m.win {
			s.Focus = i
		}
	}
	all := loadSessions(path)
	all[wd] = s
	if len(all) > maxSessions {
		dirs := make([]string, 0, len(all))
		for d := range all {
			dirs = append(dirs, d)
		}
		sort.Slice(dirs, func(i, j int) bool { return all[dirs[i]].Used.After(all[dirs[j]].Used) })
		for _, d := range dirs[maxSessions:] {
			delete(all, d)
		}
	}
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeState(path, data)
}

// writeState replaces a state file of hang's (positions, sessions) with
// data, through a temporary file of its own, so hangs quitting at the
// same time never rename each other's half-written file into place.
func writeState(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// restoreSession opens the files open when hang last quit in the working
// directory, each where its cursor was, and shows the one shown then.
// Files since deleted are skipped; open ones are not opened twice.
func (m *Model) restoreSession() error {
	path := m.sessionsFile()
	if path == "" {
		return fmt.Errorf("no state folder to keep sessions in")
	}
	wd, err := filepath.Abs(".")
	if err != nil {
		return err
	}
	s, ok := loadSessions(path)[wd]
	if !ok {
		return fmt.Errorf("no session saved for %s; one is saved when hang quits", wd)
	}
	var shown *buffer
	var gone []string // the files that are gone or cannot be opened
	for i, f := range s.Files {
		if !fileExists(f) {
			gone = append(gone, displayPath(f)+" is gone")
			continue
		}
		b, err := m.openFile(f)
		if err != nil {
			gone = append(gone, err.Error())
			continue
		}
		if i == s.Current || shown == nil {
			shown = b
		}
	}
	if shown == nil {
		return fmt.Errorf("the files of the session saved for %s are gone", wd)
	}
	if s.Layout != nil {
		m.restoreLayout(s, shown)
	} else {
		m.show(shown) // which drops the empty scratch buffer hang started with
	}
	if len(gone) > 0 {
		return fmt.Errorf("the session is restored, but %s", strings.Join(gone, "; "))
	}
	return nil
}
