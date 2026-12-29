package app

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
)

// maxFiles caps how many files the file picker lists.
const maxFiles = 100_000

// filesListed delivers the file picker's items.
type filesListed struct {
	files []string
	err   error
}

func (m *Model) openPicker(kind string) tea.Cmd {
	switch kind {
	case "files":
		m.picker, m.pickerKind = picker.New("Files"), kind
		m.picker.Loading = true
		root := m.opts.Root
		if m.filesRoot != "" {
			root = m.filesRoot
		}
		m.pickedRoot = root
		return func() tea.Msg {
			files, err := listFiles(root)
			return filesListed{files, err}
		}
	case "buffers":
		m.picker, m.pickerKind = picker.New("Buffers"), kind
		items := make([]picker.Item, 0, len(m.bufs))
		for _, b := range m.bufs {
			label := b.name()
			if b.ed.Modified(b.saved) {
				label += " [+]"
			}
			items = append(items, picker.Item{Label: label, Value: b})
		}
		m.picker.SetItems(items)
	default:
		return m.lspPicker(kind)
	}
	return nil
}

func (m *Model) filesListed(msg filesListed) {
	if m.picker == nil || m.pickerKind != "files" {
		return
	}
	if msg.err != nil {
		m.picker = nil
		m.fail("files: " + msg.err.Error())
		return
	}
	items := make([]picker.Item, len(msg.files))
	for i, f := range msg.files {
		items[i] = picker.Item{Label: f, Value: f}
	}
	m.picker.SetItems(items)
}

func (m *Model) pickerKey(k string) tea.Cmd {
	// A question of a server waits for the picker to close.
	defer m.showAsk()
	switch m.picker.Key(k) {
	case picker.Stay:
		return m.workspaceSymbolQuery()
	case picker.Close:
		if m.pickerKind == "ask" {
			m.answer(-1)
		}
		m.picker = nil
	case picker.Choose:
		item, _ := m.picker.Selected()
		m.picker = nil
		switch v := item.Value.(type) {
		case *buffer:
			m.show(v)
		case locationItem:
			m.jumpTo(v.loc, v.enc)
		case actionItem:
			return m.runAction(v)
		case lensItem:
			return m.executeLens(v.l)
		case askChoice:
			m.answer(int(v))
		case string:
			path := v
			if m.pickedRoot != "" {
				path = filepath.Join(m.pickedRoot, v)
			}
			b, err := m.openFile(path)
			if err != nil {
				m.fail(err.Error())
				return nil
			}
			m.show(b)
		}
	}
	return nil
}

// listFiles lists the files below root (the working directory if ""), as
// paths relative to it: git's view of the repository where there is one,
// otherwise a walk that skips hidden folders.
func listFiles(root string) ([]string, error) {
	dir := root
	if dir == "" {
		dir = "."
	}
	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard")
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil {
		files := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
		if len(files) == 1 && files[0] == "" {
			files = nil
		}
		if len(files) > maxFiles {
			files = files[:maxFiles]
		}
		return files, nil
	}
	var files []string
	errFull := errors.New("full")
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return nil // unreadable entries are skipped
		}
		name := d.Name()
		if d.IsDir() {
			if path != dir && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() && d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		files = append(files, filepath.ToSlash(rel))
		if len(files) >= maxFiles {
			return errFull
		}
		return nil
	})
	if errors.Is(err, errFull) {
		err = nil
	}
	return files, err
}

// filePicker opens the file picker on dir instead of the root, once.
func (m *Model) filePicker(dir string) tea.Cmd {
	m.filesRoot = dir
	defer func() { m.filesRoot = "" }()
	return m.openPicker("files")
}
