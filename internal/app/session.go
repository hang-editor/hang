package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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
		s.Files = append(s.Files, abs)
	}
	if len(s.Files) == 0 {
		return nil
	}
	s.Used = time.Now()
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
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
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
	for i, f := range s.Files {
		if !fileExists(f) {
			continue
		}
		b, err := m.openFile(f)
		if err != nil {
			return err
		}
		if i == s.Current || shown == nil {
			shown = b
		}
	}
	if shown == nil {
		return fmt.Errorf("the files of the session saved for %s are gone", wd)
	}
	m.show(shown)
	// An empty scratch buffer hang started with makes way, unless a
	// window still shows it.
	for i, b := range m.bufs {
		if b.path != "" || b.term != nil || b.run != "" || b.title != "" || b.ed.Text().Len() > 0 || b == shown {
			continue
		}
		shownSomewhere := false
		for _, w := range m.windows() {
			shownSomewhere = shownSomewhere || w.b == b
		}
		if !shownSomewhere {
			m.dropRecovery(b)
			m.detach(b)
			m.bufs = append(m.bufs[:i:i], m.bufs[i+1:]...)
		}
		break
	}
	return nil
}
