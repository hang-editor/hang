package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/recovery"
)

func TestRecovery(t *testing.T) {
	rdir := t.TempDir()
	dir := writeFiles(t, map[string]string{"f.txt": "saved\n"})
	path := filepath.Join(dir, "f.txt")
	opts := Options{RecoveryDir: rdir}

	m, err := Open([]string{path}, opts)
	if err != nil {
		t.Fatal(err)
	}
	run(m, m.saveRecovery())
	if _, ok, _ := recovery.Find(rdir, path); ok {
		t.Fatal("an unchanged buffer needs no copy")
	}
	press(m, "i x esc")
	run(m, m.saveRecovery())
	e, ok, _ := recovery.Find(rdir, path)
	if !ok || e.Text != "xsaved\n" {
		t.Fatalf("copy: %+v %v", e, ok)
	}
	// The session dies here. The next one finds the copy and offers it.
	m2, err := Open([]string{path}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if m2.b.offer == nil || !strings.Contains(m2.message, ":recover") {
		t.Fatalf("offer: %q", m2.message)
	}
	press(m2, "i y esc")
	run(m2, m2.saveRecovery())
	if e, _, _ := recovery.Find(rdir, path); e.Text != "xsaved\n" {
		t.Errorf("an undecided copy must not be overwritten: %q", e.Text)
	}
	press(m2, "u : r e c o v e r enter")
	if got := m2.b.ed.Text().String(); got != "xsaved\n" || m2.isError {
		t.Fatalf("recovered %q (%s)", got, m2.message)
	}
	press(m2, "u")
	if got := m2.b.ed.Text().String(); got != "saved\n" {
		t.Errorf("undo takes the recovery back: %q", got)
	}
	press(m2, "U i z esc")
	run(m2, m2.saveRecovery())
	if e, _, _ := recovery.Find(rdir, path); e.Text != "zxsaved\n" {
		t.Errorf("after recovering, copies go on: %q", e.Text)
	}
	press(m2, ": w enter")
	if _, ok, _ := recovery.Find(rdir, path); ok {
		t.Error("saving removes the copy")
	}
	if data, _ := os.ReadFile(path); string(data) != "zxsaved\n" {
		t.Errorf("saved %q", data)
	}
}

func TestRecoveryDiscardAndQuit(t *testing.T) {
	rdir := t.TempDir()
	dir := writeFiles(t, map[string]string{"f.txt": "saved\n"})
	path := filepath.Join(dir, "f.txt")
	if err := recovery.Write(rdir, path, "old work\n"); err != nil {
		t.Fatal(err)
	}
	m, _ := Open([]string{path}, Options{RecoveryDir: rdir})
	press(m, ": r e c o v e r - d i s c a r d enter")
	if _, ok, _ := recovery.Find(rdir, path); ok || m.b.offer != nil {
		t.Fatal(":recover-discard deletes the copy")
	}
	press(m, "i x esc")
	run(m, m.saveRecovery())
	press(m, "u")
	run(m, m.saveRecovery())
	if _, ok, _ := recovery.Find(rdir, path); ok {
		t.Error("undoing back to the saved text removes the copy")
	}
	press(m, "i x esc")
	run(m, m.saveRecovery())
	press(m, ": q ! enter")
	if _, ok, _ := recovery.Find(rdir, path); ok || !m.quitting {
		t.Error(":q! throws the changes away, and their copy")
	}

	// A copy equal to the file is a leftover of nothing.
	recovery.Write(rdir, path, "saved\n")
	m, _ = Open([]string{path}, Options{RecoveryDir: rdir})
	if _, ok, _ := recovery.Find(rdir, path); ok || m.b.offer != nil {
		t.Error("a copy equal to the file is removed")
	}
}

func TestNoRecoveryWithoutDir(t *testing.T) {
	m := New("f.txt", "a", Options{})
	press(m, "i x esc")
	if m.tickRecovery() != nil {
		t.Error("no ticks without a recovery folder")
	}
}
