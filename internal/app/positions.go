package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// maxPositions is how many files' cursor positions are kept.
const maxPositions = 1000

// position is where the cursor was in a file when hang last left it: a
// line and a byte column in it, which survive edits made elsewhere better
// than an offset; and the file's breakpoints.
type position struct {
	Line        int               `json:"line"`
	Column      int               `json:"column"`
	Used        time.Time         `json:"used"`
	Breakpoints []savedBreakpoint `json:"breakpoints,omitempty"`
}

// savedBreakpoint is a remembered breakpoint, its line from 0.
type savedBreakpoint struct {
	Line      int    `json:"line"`
	Condition string `json:"condition,omitempty"`
	Log       string `json:"log,omitempty"`
	Hits      string `json:"hits,omitempty"`
}

// positionsFile is where the positions are kept, "" without a state folder.
func (m *Model) positionsFile() string {
	if m.opts.StateDir == "" {
		return ""
	}
	return filepath.Join(m.opts.StateDir, "positions.json")
}

// loadPositions reads the positions file; a missing or broken one is empty.
func loadPositions(path string) map[string]position {
	out := map[string]position{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

// restorePosition puts b's cursor where it was when hang last left the
// file, and has the window show it, and sets its breakpoints again.
func (m *Model) restorePosition(b *buffer) {
	path := m.positionsFile()
	if path == "" || b.path == "" {
		return
	}
	if m.positions == nil {
		m.positions = loadPositions(path)
	}
	abs, err := filepath.Abs(b.path)
	if err != nil {
		return
	}
	p, ok := m.positions[abs]
	if ok && len(p.Breakpoints) > 0 {
		bps := make([]editor.Breakpoint, len(p.Breakpoints))
		for i, s := range p.Breakpoints {
			bps[i] = editor.Breakpoint{Line: s.Line, Condition: s.Condition, Log: s.Log, Hits: s.Hits}
		}
		b.ed.SetBreakpointList(bps)
	}
	t := b.ed.Text()
	if !ok || p.Line <= 0 || p.Line >= t.LenLines() {
		return
	}
	start := t.LineStart(p.Line)
	end := t.LineStart(p.Line + 1)
	if p.Line < t.LenLines()-1 {
		end-- // before the line break
	}
	at := start + min(max(p.Column, 0), end-start)
	b.ed.SetSelection(text.Selection{Ranges: []text.Range{text.Point(at)}}.EnsureInvariants(t))
	b.reveal = true
}

// rememberPosition keeps where b's cursor is, to be saved by savePositions.
func (m *Model) rememberPosition(b *buffer) {
	if m.positionsFile() == "" || b.path == "" || b.term != nil {
		return
	}
	abs, err := filepath.Abs(b.path)
	if err != nil {
		return
	}
	if m.positions == nil {
		m.positions = loadPositions(m.positionsFile())
	}
	t := b.ed.Text()
	pos := b.ed.Selection().PrimaryRange().Cursor(t)
	line := t.ByteToLine(pos)
	var bps []savedBreakpoint
	for _, bp := range b.ed.BreakpointList() {
		bps = append(bps, savedBreakpoint{bp.Line, bp.Condition, bp.Log, bp.Hits})
	}
	m.positions[abs] = position{Line: line, Column: pos - t.LineStart(line), Used: time.Now(), Breakpoints: bps}
	m.positionsChanged = true
}

// savePositions remembers every open file's position and writes them,
// merged with what other hangs wrote meanwhile, the newest of each file
// winning, keeping the most recently used.
func (m *Model) savePositions() error {
	path := m.positionsFile()
	if path == "" {
		return nil
	}
	for _, b := range m.bufs {
		m.rememberPosition(b)
	}
	if !m.positionsChanged {
		return nil
	}
	all := loadPositions(path)
	for f, p := range m.positions {
		if q, ok := all[f]; !ok || p.Used.After(q.Used) {
			all[f] = p
		}
	}
	if len(all) > maxPositions {
		files := make([]string, 0, len(all))
		for f := range all {
			files = append(files, f)
		}
		sort.Slice(files, func(i, j int) bool { return all[files[i]].Used.After(all[files[j]].Used) })
		for _, f := range files[maxPositions:] {
			delete(all, f)
		}
	}
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	m.positionsChanged = false
	return os.Rename(tmp, path)
}

// revealCursor scrolls the window to a restored cursor once it has a size.
func (m *Model) revealCursor() {
	if m.b != nil && m.b.reveal && m.textHeight() > 0 {
		m.b.reveal = false
		m.scroll()
	}
}
