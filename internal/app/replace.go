package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/editorconfig"
	"github.com/hang-editor/hang/internal/text"
	"github.com/hang-editor/hang/internal/ui/picker"
)

// searchRegexp compiles a search pattern as global-search does: by line
// (^ and $ match at line breaks), case-insensitive unless it has an
// upper-case letter.
func searchRegexp(pattern string) (*regexp.Regexp, error) {
	flags := "(?m)"
	if !editor.HasUpper(pattern) {
		flags = "(?mi)"
	}
	re, err := regexp.Compile(flags + editor.UnicodePattern(pattern))
	if err != nil {
		return nil, errors.New(editor.RegexError(pattern, err))
	}
	return re, nil
}

type replaceFound struct {
	seq         int
	pattern     string
	re          *regexp.Regexp
	replacement string
	// files are those on disk that match, by absolute path, with their
	// text read as their .editorconfig says; ecErr is the first error
	// reading an .editorconfig.
	files []matchedFile
	err   error
	ecErr error
}

// matchedFile is a file on disk :replace-all found a match in.
type matchedFile struct{ path, text string }

// replaceCommand parses ":replace <regex> <replacement>" (the shown
// buffer) and ":replace-all" (the workspace): the regex is the first word
// (spaces as \s or \x20), the replacement the rest of the line, with $1
// or ${name} for groups. Both open the Replace picker.
func (m *Model) replaceCommand(name, pattern, replacement string) tea.Cmd {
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
		m.replacePicker(pattern, re, replacement, []*replaceFile{{m.b, m.b.path, m.b.ed.Text().String(), m.selectedRanges()}})
		return nil
	}
	m.searchSeq++
	seq, root := m.searchSeq, m.opts.Root
	m.message = "replacing…"
	return func() tea.Msg {
		files, ecErr, err := filesMatching(root, re)
		return replaceFound{seq, pattern, re, replacement, files, err, ecErr}
	}
}

// filesMatching lists the workspace's text files (as global-search
// searches them) whose contents on disk match, with their text read as
// their .editorconfig says: all away from the update loop, as many files
// may match.
func filesMatching(root string, re *regexp.Regexp) (out []matchedFile, ecErr, err error) {
	files, err := listFiles(root)
	if err != nil {
		return nil, nil, err
	}
	dir := root
	if dir == "" {
		dir = "."
	}
	for _, f := range files {
		path := filepath.Join(dir, filepath.FromSlash(f))
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxSearchFile {
			continue
		}
		contents, ok := readText(path, "", "")
		if !ok || !re.MatchString(contents) {
			continue
		}
		ec, err := editorconfig.For(path)
		if err != nil && ecErr == nil {
			ecErr = err
		}
		if contents, ok = readText(path, ec["charset"], ec["end_of_line"]); !ok {
			continue
		}
		abs, _ := filepath.Abs(path)
		out = append(out, matchedFile{abs, contents})
	}
	return out, ecErr, nil
}

// replaceFile is a file :replace-all found matches in: its text when
// searched, which it must still have when they are replaced.
type replaceFile struct {
	b    *buffer // the buffer searched, nil for a file that was not open
	path string
	base string
	// within, when set, are the byte ranges matches must lie in: the
	// selections :replace replaces in.
	within [][2]int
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
	if msg.ecErr != nil {
		m.fail(".editorconfig: " + msg.ecErr.Error())
	}
	root, _ := filepath.Abs(m.opts.Root)
	read := map[string]string{}
	var paths []string
	for _, f := range msg.files {
		read[f.path] = f.text
		paths = append(paths, f.path)
	}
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
			files = append(files, &replaceFile{b: b, path: path, base: b.ed.Text().String()})
			continue
		}
		contents, ok := read[path]
		if !ok {
			continue // an open buffer's file, since closed
		}
		files = append(files, &replaceFile{path: path, base: contents})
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
			if !inside(f.within, it.from, it.to) {
				continue
			}
			it.file = f
			items = append(items, picker.Item{Label: replaceLabel(name, f.base, it), Value: it})
		}
	}
	where := ""
	if len(files) == 1 && files[0].within != nil {
		where = " in the selections"
	}
	if len(items) == 0 {
		m.message = "no matches for " + pattern + where
		return
	}
	m.picker, m.pickerKind = picker.New("Replace "+pattern+" → "+replacement+where), "replace"
	m.picker.Ordered, m.picker.Checkable = true, true
	m.picker.SetItems(items)
}

// numberedGroups writes $1 followed by a letter, digit or _ as ${1}:
// Go would read $1x as a group named "1x", which no group can be, and
// insert nothing. $$ stays a dollar sign.
func numberedGroups(r string) string {
	var b strings.Builder
	for i := 0; i < len(r); i++ {
		if r[i] != '$' || i+1 >= len(r) {
			b.WriteByte(r[i])
			continue
		}
		if r[i+1] == '$' {
			b.WriteString("$$")
			i++
			continue
		}
		j := i + 1
		for j < len(r) && r[j] >= '0' && r[j] <= '9' {
			j++
		}
		if j == i+1 || j == len(r) || !isWordByte(r[j]) {
			b.WriteByte('$')
			continue
		}
		b.WriteString("${" + r[i+1:j] + "}")
		i = j - 1
	}
	return b.String()
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// replacements are a text's matches that the replacement changes.
func replacements(s string, re *regexp.Regexp, replacement string) []replaceItem {
	replacement = numberedGroups(replacement)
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
	var stale, busy []string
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
		if b.ed.Busy() != "" {
			busy = append(busy, displayPath(f.path)+" ("+b.ed.Busy()+" is running there)")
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
	m.message = "replaced " + counted(n, "match", "matches") + " in " + counted(files, "file", "files") + "; :wa writes them"
	if len(stale) > 0 {
		m.message += "; changed since the search, left alone: " + strings.Join(stale, ", ")
	}
	if len(busy) > 0 {
		m.message += "; left alone: " + strings.Join(busy, ", ")
	}
	if len(stale)+len(busy) > 0 {
		m.fail(m.message)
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

// selectedRanges are the buffer's selections as byte ranges, when one of
// them covers more than a character; nil when they are all cursors, for
// the whole buffer.
func (m *Model) selectedRanges() [][2]int {
	t := m.b.ed.Text()
	var out [][2]int
	wide := false
	for _, r := range m.b.ed.Selection().Ranges {
		from, to := r.From(), r.To()
		if utf8.RuneCountInString(t.Slice(from, to)) > 1 {
			wide = true
		}
		out = append(out, [2]int{from, to})
	}
	if !wide {
		return nil
	}
	return out
}

// inside reports whether from..to lies in one of ranges, or ranges is nil.
func inside(ranges [][2]int, from, to int) bool {
	if ranges == nil {
		return true
	}
	for _, r := range ranges {
		if from >= r[0] && to <= r[1] {
			return true
		}
	}
	return false
}
