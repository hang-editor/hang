package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestSessionRestore(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\n", "b.txt": "two\nlines\n", "c.txt": "three\n", "d.txt": "four\n"})
	t.Chdir(dir)
	state := t.TempDir()

	// Nothing saved yet.
	m, err := Open(nil, Options{StateDir: state, Restore: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.message, "no session saved") {
		t.Errorf("without a session: %q", m.message)
	}

	m, err = Open([]string{"a.txt", "b.txt", "c.txt", "d.txt"}, Options{StateDir: state})
	if err != nil {
		t.Fatal(err)
	}
	cmdline(m, "buffer-next")
	press(m, "j") // b.txt, on its second line
	m.Close()

	// c.txt goes away before the next start, and d.txt may no longer be
	// read: the others open all the same.
	if err := os.Remove(filepath.Join(dir, "c.txt")); err != nil {
		t.Fatal(err)
	}
	unreadable := runtime.GOOS != "windows" && os.Geteuid() != 0
	if unreadable {
		if err := os.Chmod(filepath.Join(dir, "d.txt"), 0); err != nil {
			t.Fatal(err)
		}
	} else if err := os.Remove(filepath.Join(dir, "d.txt")); err != nil {
		t.Fatal(err)
	}
	m, err = Open(nil, Options{StateDir: state, Restore: true})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range m.bufs {
		names = append(names, filepath.Base(b.path))
	}
	if strings.Join(names, " ") != "a.txt b.txt" {
		t.Errorf("buffers %v, want a.txt b.txt (no scratch, no deleted file)", names)
	}
	if !m.isError || !strings.Contains(m.message, "the session is restored, but c.txt is gone") || unreadable && !strings.Contains(m.message, "d.txt") {
		t.Errorf("message %q", m.message)
	}
	if filepath.Base(m.b.path) != "b.txt" {
		t.Errorf("shown %q, want b.txt", m.b.path)
	}
	if l, _ := cursorLineCol(m); l != 1 {
		t.Errorf("cursor on line %d, want 1", l)
	}

	// :session-restore does the same while working, without doubles.
	cmdline(m, "session-restore")
	if len(m.bufs) != 2 {
		t.Errorf("%d buffers after restoring again", len(m.bufs))
	}
}

func TestSessionRestoresWindows(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\n", "b.txt": "two\n"})
	t.Chdir(dir)
	state := t.TempDir()
	m, err := Open([]string{"a.txt", "b.txt"}, Options{StateDir: state})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 20)
	cmdline(m, "vsplit")      // a.txt | a.txt, the right one focused
	cmdline(m, "buffer-next") // right: b.txt
	cmdline(m, "hsplit")      // right: b.txt over b.txt, the lower focused
	m.Close()

	m, err = Open(nil, Options{StateDir: state, Restore: true})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 20)
	var shown []string
	for _, w := range m.windows() {
		shown = append(shown, filepath.Base(w.b.path))
	}
	if strings.Join(shown, " ") != "a.txt b.txt b.txt" {
		t.Errorf("windows show %v", shown)
	}
	if !m.root.vertical || len(m.root.children) != 2 || m.root.children[1].vertical || len(m.root.children[1].children) != 2 {
		t.Errorf("layout lost its shape")
	}
	if ws := m.windows(); m.win != ws[2] {
		t.Errorf("focus not on the lower right window")
	}
	if len(m.bufs) != 2 {
		t.Errorf("%d buffers, want 2 (the scratch buffer dropped)", len(m.bufs))
	}
}

// State files written at the same time end up whole, one writer's, with
// no temporary files left.
func TestWriteStateConcurrently(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "positions.json")
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, _ := json.Marshal(map[string]string{"writer": strings.Repeat(strconv.Itoa(i), 20000)})
			if err := writeState(path, data); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var got map[string]string
	data, _ := os.ReadFile(path)
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("the file is broken: %v", err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("%d files left", len(files))
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode().Perm())
	}
}
