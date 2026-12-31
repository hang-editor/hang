// Package recovery keeps copies of unsaved buffers, so that a crashed or
// killed session loses at most a few seconds of work. Each edited file has
// one recovery file, named after a hash of its absolute path.
package recovery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Entry is one recovery file.
type Entry struct {
	// Path is the edited file's absolute path.
	Path string `json:"path"`
	// Text is the buffer's unsaved text.
	Text string `json:"text"`
	// PID is the process that wrote the entry; while it runs, the entry is
	// its live copy, not a leftover.
	PID int `json:"pid"`
	// Written is when the entry was written.
	Written time.Time `json:"written"`
}

// Dir returns where recovery files go: $XDG_STATE_HOME/hang/recovery, or
// ~/.local/state/hang/recovery.
func Dir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "hang", "recovery")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state", "hang", "recovery")
}

// file returns the recovery file of path.
func file(dir, path string) (string, string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(dir, hex.EncodeToString(sum[:12])+".json"), abs, nil
}

// Write stores text as the recovery copy of path, for this process. The
// file is readable by the user only, since buffers may hold secrets.
func Write(dir, path, text string) error {
	name, abs, err := file(dir, path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(Entry{Path: abs, Text: text, PID: os.Getpid(), Written: time.Now()})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), name)
}

// Find returns the recovery copy of path, if there is one.
func Find(dir, path string) (Entry, bool, error) {
	name, abs, err := file(dir, path)
	if err != nil {
		return Entry{}, false, err
	}
	data, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return Entry{}, false, fmt.Errorf("%w: %s: %v", ErrDamaged, name, err)
	}
	if e.Path != abs {
		return Entry{}, false, nil // a hash collision, however unlikely
	}
	return e, true, nil
}

// ErrDamaged is Find's error for a copy that cannot be read back, as one
// cut short by a full disk.
var ErrDamaged = errors.New("damaged")

// Remove deletes the recovery copy of path; a missing one is no error.
func Remove(dir, path string) error {
	name, _, err := file(dir, path)
	if err != nil {
		return err
	}
	if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Live reports whether the entry's process is another one still running,
// so the entry is not a leftover.
func (e Entry) Live() bool {
	return e.PID != os.Getpid() && processRunning(e.PID)
}
