package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/ui/picker"
)

// maxSearchResults caps the global search's matches; larger files and
// binary ones are skipped.
const (
	maxSearchResults = 2000
	maxSearchFile    = 4 << 20
)

// grepItem is a global search match: a 1-based line and byte column.
type grepItem struct {
	path      string
	line, col int
}

type searchResults struct {
	seq   int
	items []picker.Item
	err   error
}

// globalSearchQuery searches the files again when the pattern changed, as
// Helix's global-search: the pattern is a regex, case-insensitive unless
// it has an upper-case letter.
func (m *Model) globalSearchQuery() tea.Cmd {
	if m.picker == nil || m.pickerKind != "global-search" || m.picker.Query() == m.searchQuery {
		return nil
	}
	m.searchQuery = m.picker.Query()
	m.searchSeq++
	seq, query, root := m.searchSeq, m.searchQuery, m.opts.Root
	if query == "" {
		m.picker.SetItems(nil)
		return nil
	}
	m.picker.Loading = true
	return func() tea.Msg {
		items, err := globalSearch(root, query)
		return searchResults{seq, items, err}
	}
}

func (m *Model) searchResults(msg searchResults) {
	if msg.seq != m.searchSeq || m.picker == nil || m.pickerKind != "global-search" {
		return
	}
	m.picker.Loading = false
	if msg.err != nil {
		m.picker.SetItems(nil)
		m.fail(msg.err.Error())
		return
	}
	m.picker.SetItems(msg.items)
}

// toggleStaged is alt+s in the changed files picker: it stages the
// selected file's changes, or unstages them when all are staged, and lists
// the files again.
func (m *Model) toggleStaged() tea.Cmd {
	it, ok := m.picker.Selected()
	v, isChanged := it.Value.(changedItem)
	if !ok || !isChanged {
		return nil
	}
	root := m.opts.Root
	return func() tea.Msg {
		dir, name := filepath.Dir(v.path), filepath.Base(v.path)
		args, verb := []string{"add", "-A", "--", name}, "Staged "
		if v.staged && !v.unstaged {
			args, verb = []string{"restore", "--staged", "--", name}, "Unstaged "
		}
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		literalPaths(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return changedList{err: fmt.Errorf("git %s: %s", args[0], msg), keep: v.path}
		}
		list := changedFiles(root).(changedList)
		list.keep, list.message = v.path, verb+name
		return list
	}
}

func globalSearch(root, query string) ([]picker.Item, error) {
	re, err := searchRegexp(query)
	if err != nil {
		return nil, err
	}
	files, err := listFiles(root)
	if err != nil {
		return nil, err
	}
	dir := root
	if dir == "" {
		dir = "."
	}
	var items []picker.Item
	for _, f := range files {
		path := filepath.Join(dir, filepath.FromSlash(f))
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxSearchFile {
			continue
		}
		contents, ok := readText(path, "", "")
		if !ok {
			continue
		}
		abs, _ := filepath.Abs(path)
		for n, line := range strings.Split(contents, "\n") {
			loc := re.FindStringIndex(line)
			if loc == nil {
				continue
			}
			label := fmt.Sprintf("%s:%d  %s", f, n+1, strings.TrimSpace(line))
			items = append(items, picker.Item{Label: label, Value: grepItem{abs, n + 1, loc[0] + 1}})
			if len(items) >= maxSearchResults {
				return items, nil
			}
		}
	}
	return items, nil
}

// changedItem is a file git reports as changed.
type changedItem struct {
	path    string
	deleted bool
	// staged and unstaged say where the file's changes are: in the index,
	// in the work tree, or both.
	staged, unstaged bool
}

type changedList struct {
	items []picker.Item
	err   error
	// keep is the file to select again, after alt+s.
	keep string
	// message reports what alt+s did.
	message string
}

// changedFiles lists what git status reports, as Helix's
// changed-file-picker: modified, added (or untracked), deleted, renamed
// and conflicted files.
func changedFiles(root string) tea.Msg {
	dir := root
	if dir == "" {
		dir = "."
	}
	top, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return changedList{err: fmt.Errorf("not in a git repository")}
	}
	repo := strings.TrimSpace(string(top))
	out, err := exec.Command("git", "-C", repo, "status", "--porcelain=v1", "-z", "--untracked-files=all").Output()
	if err != nil {
		return changedList{err: err}
	}
	var items []picker.Item
	var rows [][]string
	var values []changedItem
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		e := fields[i]
		if len(e) < 4 {
			continue
		}
		x, y, path := e[0], e[1], e[3:]
		kind := "modified"
		switch {
		case x == 'U' || y == 'U' || x == 'A' && y == 'A' || x == 'D' && y == 'D':
			kind = "conflict"
		case x == 'R' || y == 'R' || x == 'C' || y == 'C':
			kind = "renamed"
			if x == 'C' || y == 'C' {
				kind = "copied"
			}
			i++ // the old name follows
		case x == '?' || x == 'A':
			kind = "added"
		case x == 'D' || y == 'D':
			kind = "deleted"
		}
		abs := filepath.Join(repo, filepath.FromSlash(path))
		staged, unstaged := x != ' ' && x != '?', y != ' '
		state := ""
		switch {
		case kind == "conflict":
		case staged && unstaged:
			state = "partly staged"
		case staged:
			state = "staged"
		}
		rows = append(rows, []string{kind, state, path})
		values = append(values, changedItem{abs, kind == "deleted", staged, unstaged})
	}
	for i, label := range picker.Columns(rows) {
		items = append(items, picker.Item{Label: label, Value: values[i]})
	}
	return changedList{items: items}
}

func (m *Model) changedList(msg changedList) {
	if m.picker == nil || m.pickerKind != "changed_files" {
		return
	}
	if msg.err != nil && msg.keep != "" { // alt+s failed: keep the list
		m.fail(msg.err.Error())
		return
	}
	if msg.err != nil {
		m.picker = nil
		m.fail(msg.err.Error())
		return
	}
	m.picker.SetItems(msg.items)
	if msg.message != "" { // alt+s changed the index
		m.reloadBases()
	}
	if msg.keep != "" {
		m.picker.Reselect(func(it picker.Item) bool { v, _ := it.Value.(changedItem); return v.path == msg.keep })
	}
	if msg.message != "" {
		m.message = msg.message
	}
}
