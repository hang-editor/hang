package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/text"
	"code.knabel.dev/zirric-lang/hang/internal/ui/picker"
)

// searchRegexp compiles a search pattern as global_search does: by line
// (^ and $ match at line breaks), case-insensitive unless it has an
// upper-case letter.
func searchRegexp(pattern string) (*regexp.Regexp, error) {
	flags := "(?m)"
	if !strings.ContainsFunc(pattern, unicode.IsUpper) {
		flags = "(?mi)"
	}
	re, err := regexp.Compile(flags + pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex: %v", err)
	}
	return re, nil
}

type replaceFound struct {
	seq         int
	pattern     string
	re          *regexp.Regexp
	replacement string
	paths       []string // absolute, of files on disk that match
	err         error
}

// replaceCommand parses ":replace <regex> <replacement>" (the shown
// buffer) and ":replace-all" (the workspace): the regex is the first word
// (spaces as \s or \x20), the replacement the rest of the line, with $1
// or ${name} for groups. Both open the Replace picker.
func (m *Model) replaceCommand(name, rest string) tea.Cmd {
	rest = strings.TrimLeft(rest, " \t")
	pattern, replacement, _ := strings.Cut(rest, " ")
	if pattern == "" {
		m.fail(":" + name + " takes a regex and a replacement")
		return nil
	}
	re, err := searchRegexp(pattern)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	if name == "replace" {
		m.replacePicker(pattern, re, replacement, []*replaceFile{{m.b, m.b.path, m.b.ed.Text().String()}})
		return nil
	}
	m.searchSeq++
	seq, root := m.searchSeq, m.opts.Root
	m.message = "replacing…"
	return func() tea.Msg {
		paths, err := filesMatching(root, re)
		return replaceFound{seq, pattern, re, replacement, paths, err}
	}
}

// filesMatching lists the workspace's text files (as global_search
// searches them) whose contents on disk match.
func filesMatching(root string, re *regexp.Regexp) ([]string, error) {
	files, err := listFiles(root)
	if err != nil {
		return nil, err
	}
	dir := root
	if dir == "" {
		dir = "."
	}
	var out []string
	for _, f := range files {
		path := filepath.Join(dir, filepath.FromSlash(f))
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxSearchFile {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 || !re.Match(data) {
			continue
		}
		abs, _ := filepath.Abs(path)
		out = append(out, abs)
	}
	return out, nil
}

// replaceFile is a file :replace-all found matches in: its text when
// searched, which it must still have when they are replaced.
type replaceFile struct {
	b    *buffer // the buffer searched, nil for a file that was not open
	path string
	base string
}

// replaceItem is one match in the Replace picker.
type replaceItem struct {
	file     *replaceFile
	from, to int
	text     string // what replaces it
	line     int    // 0-based
}

// replaceFound lists every match of the files that matched on disk and
// of open buffers below the root (as edited) in the Replace picker, all
// checked: tab and ctrl+a uncheck the ones to keep, enter replaces.
func (m *Model) replaceFound(msg replaceFound) {
	if msg.seq != m.searchSeq {
		return
	}
	m.message = ""
	if msg.err != nil {
		m.fail(msg.err.Error())
		return
	}
	root, _ := filepath.Abs(m.opts.Root)
	paths := append([]string{}, msg.paths...)
	for _, b := range m.bufs {
		if b.path == "" {
			continue
		}
		abs, _ := filepath.Abs(b.path)
		if rel, err := filepath.Rel(root, abs); err == nil && !strings.HasPrefix(rel, "..") {
			paths = append(paths, abs)
		}
	}
	sort.Strings(paths)
	var files []*replaceFile
	seen := map[string]bool{}
	for _, path := range paths {
		if seen[path] {
			continue
		}
		seen[path] = true
		if b := m.bufferOf(path); b != nil {
			files = append(files, &replaceFile{b, path, b.ed.Text().String()})
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
			continue
		}
		files = append(files, &replaceFile{nil, path, string(data)})
	}
	m.replacePicker(msg.pattern, msg.re, msg.replacement, files)
}

// replacePicker lists the matches of files in the Replace picker, all
// checked.
func (m *Model) replacePicker(pattern string, re *regexp.Regexp, replacement string, files []*replaceFile) {
	var items []picker.Item
	for _, f := range files {
		name := f.path
		if f.b != nil {
			name = f.b.name()
		}
		for _, it := range replacements(f.base, re, replacement) {
			it.file = f
			items = append(items, picker.Item{Label: replaceLabel(name, f.base, it), Value: it})
		}
	}
	if len(items) == 0 {
		m.message = "no matches for " + pattern
		return
	}
	m.picker, m.pickerKind = picker.New("Replace "+pattern+" → "+replacement), "replace"
	m.picker.Ordered, m.picker.Checkable = true, true
	m.picker.SetItems(items)
}

// replacements are a text's matches that the replacement changes.
func replacements(s string, re *regexp.Regexp, replacement string) []replaceItem {
	var out []replaceItem
	line, lineAt := 0, 0
	for _, loc := range re.FindAllStringSubmatchIndex(s, -1) {
		repl := string(re.ExpandString(nil, replacement, s, loc))
		if repl == s[loc[0]:loc[1]] {
			continue
		}
		line += strings.Count(s[lineAt:loc[0]], "\n")
		lineAt = loc[0]
		out = append(out, replaceItem{from: loc[0], to: loc[1], text: repl, line: line})
	}
	return out
}

// replaceLabel shows a match as "path:line  before → after", its lines
// joined.
func replaceLabel(path, s string, it replaceItem) string {
	ls := strings.LastIndexByte(s[:it.from], '\n') + 1
	le := strings.IndexByte(s[it.to:], '\n')
	if le < 0 {
		le = len(s)
	} else {
		le += it.to
	}
	before := s[ls:le]
	after := s[ls:it.from] + it.text + s[it.to:le]
	oneLine := func(x string) string { return strings.TrimSpace(strings.ReplaceAll(x, "\n", "⏎")) }
	return fmt.Sprintf("%s:%d  %s → %s", displayPath(path), it.line+1, oneLine(before), oneLine(after))
}

// applyReplace replaces the checked matches, file by file as one undo
// step each, in buffers (files not open are opened); a file that changed
// since the search is left alone. Nothing is written.
func (m *Model) applyReplace(items []picker.Item) {
	byFile := map[*replaceFile][]text.Edit{}
	var order []*replaceFile
	for _, it := range items {
		r := it.Value.(replaceItem)
		if byFile[r.file] == nil {
			order = append(order, r.file)
		}
		byFile[r.file] = append(byFile[r.file], text.Edit{From: r.from, To: r.to, Text: r.text})
	}
	n, files := 0, 0
	var stale []string
	for _, f := range order {
		b := f.b
		if b == nil || !slices.Contains(m.bufs, b) { // closed meanwhile
			b = m.bufferOf(f.path)
		}
		if b == nil && f.path == "" {
			stale = append(stale, "a closed buffer")
			continue
		}
		if b == nil {
			var err error
			if b, err = m.openFile(f.path); err != nil {
				m.fail(err.Error())
				return
			}
		}
		if b.ed.Text().String() != f.base {
			stale = append(stale, displayPath(f.path))
			continue
		}
		b.ed.Commit()
		if err := b.ed.ApplyEdits(byFile[f]); err != nil {
			m.fail(displayPath(f.path) + ": " + err.Error())
			return
		}
		b.ed.Commit()
		n += len(byFile[f])
		files++
	}
	m.message = fmt.Sprintf("replaced %d match(es) in %d file(s); :wa writes them", n, files)
	if len(stale) > 0 {
		m.fail(m.message + "; changed since the search, left alone: " + strings.Join(stale, ", "))
	}
	m.scroll()
}

// replaceFromSearch closes the global search and starts a :replace-all of
// its pattern on the command line, for the replacement to be typed.
func (m *Model) replaceFromSearch() {
	q := strings.ReplaceAll(m.picker.Query(), " ", `\x20`)
	m.closePicker()
	m.b.ed.OpenPromptWith(":", "replace-all "+q+" ", func(e *editor.Editor, line string) { e.Emit(editor.CommandLine{Line: line}) })
}
