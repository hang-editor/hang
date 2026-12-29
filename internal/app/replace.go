package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/text"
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

// replaceAllCommand parses ":replace-all <regex> <replacement>": the
// regex is the first word (spaces as \s or \x20), the replacement the
// rest of the line, with $1 or ${name} for groups.
func (m *Model) replaceAllCommand(rest string) tea.Cmd {
	rest = strings.TrimLeft(rest, " \t")
	pattern, replacement, _ := strings.Cut(rest, " ")
	if pattern == "" {
		m.fail(":replace-all takes a regex and a replacement")
		return nil
	}
	re, err := searchRegexp(pattern)
	if err != nil {
		m.fail(err.Error())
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

// replaceFound replaces in the files that matched and in open buffers
// below the root: each buffer's matches are one undo step, and nothing
// is written (:wa writes it all).
func (m *Model) replaceFound(msg replaceFound) {
	if msg.seq != m.searchSeq {
		return
	}
	if msg.err != nil {
		m.fail(msg.err.Error())
		return
	}
	root, _ := filepath.Abs(m.opts.Root)
	seen := map[string]bool{}
	paths := append([]string{}, msg.paths...)
	for _, b := range m.bufs { // open buffers, as edited, count too
		if b.path == "" {
			continue
		}
		abs, _ := filepath.Abs(b.path)
		if rel, err := filepath.Rel(root, abs); err == nil && !strings.HasPrefix(rel, "..") {
			paths = append(paths, abs)
		}
	}
	sort.Strings(paths)
	matches, files := 0, 0
	for _, path := range paths {
		if seen[path] {
			continue
		}
		seen[path] = true
		b := m.bufferOf(path)
		if b == nil {
			var err error
			if b, err = m.openFile(path); err != nil {
				m.fail(err.Error())
				return
			}
		}
		n, err := replaceInBuffer(b.ed, msg.re, msg.replacement)
		if err != nil {
			m.fail(displayPath(path) + ": " + err.Error())
			return
		}
		if n > 0 {
			matches += n
			files++
		}
	}
	if matches == 0 {
		m.message = "no matches for " + msg.pattern
		return
	}
	m.message = fmt.Sprintf("replaced %d match(es) in %d file(s); :wa writes them", matches, files)
	m.scroll()
}

// replaceInBuffer replaces every match in an editor's text as one undo
// step and returns how many there were.
func replaceInBuffer(ed *editor.Editor, re *regexp.Regexp, replacement string) (int, error) {
	s := ed.Text().String()
	locs := re.FindAllStringSubmatchIndex(s, -1)
	var edits []text.Edit
	for _, loc := range locs {
		if loc[0] == loc[1] && len(locs) > 1 && replacement == "" {
			continue // an empty match replaced by nothing changes nothing
		}
		out := re.ExpandString(nil, replacement, s, loc)
		if string(out) == s[loc[0]:loc[1]] {
			continue
		}
		edits = append(edits, text.Edit{From: loc[0], To: loc[1], Text: string(out)})
	}
	if len(edits) == 0 {
		return 0, nil
	}
	ed.Commit()
	if err := ed.ApplyEdits(edits); err != nil {
		return 0, err
	}
	ed.Commit()
	return len(edits), nil
}

// replaceFromSearch closes the global search and starts a :replace-all of
// its pattern on the command line, for the replacement to be typed.
func (m *Model) replaceFromSearch() {
	q := strings.ReplaceAll(m.picker.Query(), " ", `\x20`)
	m.closePicker()
	m.b.ed.OpenPromptWith(":", "replace-all "+q+" ", func(e *editor.Editor, line string) { e.Emit(editor.CommandLine{Line: line}) })
}
