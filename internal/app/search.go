package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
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
// Helix's global_search: the pattern is a regex, case-insensitive unless
// it has an upper-case letter.
func (m *Model) globalSearchQuery() tea.Cmd {
	if m.picker == nil || m.pickerKind != "global_search" || m.picker.Query() == m.searchQuery {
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
	if msg.seq != m.searchSeq || m.picker == nil || m.pickerKind != "global_search" {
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

func globalSearch(root, query string) ([]picker.Item, error) {
	if !strings.ContainsFunc(query, unicode.IsUpper) {
		query = "(?i)" + query
	}
	re, err := regexp.Compile(query)
	if err != nil {
		return nil, fmt.Errorf("invalid regex: %v", err)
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
		data, err := os.ReadFile(path)
		if err != nil || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
			continue
		}
		abs, _ := filepath.Abs(path)
		for n, line := range strings.Split(string(data), "\n") {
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
}

type changedList struct {
	items []picker.Item
	err   error
}

// changedFiles lists what git status reports, as Helix's
// changed_file_picker: modified, added (or untracked), deleted, renamed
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
		case x == 'R' || y == 'R':
			kind = "renamed"
			i++ // the old name follows
		case x == '?' || x == 'A':
			kind = "added"
		case x == 'D' || y == 'D':
			kind = "deleted"
		}
		abs := filepath.Join(repo, filepath.FromSlash(path))
		items = append(items, picker.Item{Label: fmt.Sprintf("%-8s  %s", kind, path), Value: changedItem{abs, kind == "deleted"}})
	}
	return changedList{items: items}
}

func (m *Model) changedList(msg changedList) {
	if m.picker == nil || m.pickerKind != "changed_files" {
		return
	}
	if msg.err != nil {
		m.picker = nil
		m.fail(msg.err.Error())
		return
	}
	m.picker.SetItems(msg.items)
}
