package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/rivo/uniseg"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
	"github.com/hang-editor/hang/internal/ui/picker"
)

// minPreviewWidth is the screen width from which pickers show a preview
// of the selected item next to them, as Helix's.
const minPreviewWidth = 72

// previewMaxBytes is the most of a file a preview reads.
const previewMaxBytes = 256 << 10

// preview is what a picker item shows: a document or a folder.
type preview struct {
	title string
	text  text.Rope
	hl    []syntax.Span
	line  int    // the line to show and mark, -1 for none
	note  string // instead of text: a folder's entries, "binary", an error
	lines []string
	// diff colors lines by their first character, as a diff's.
	diff bool
	// lexPath names the file whose text still is to be highlighted, in
	// the background (syncPreviewLex); of is the cached preview this one
	// copies.
	lexPath string
	of      *preview
}

// previewCache keeps files read for previews by path; pickers drop it.
type previewCache map[string]*preview

// previewOf returns the preview of a picker item's value, if it has one.
func (m *Model) previewOf(v any) *preview {
	line := -1
	var path string
	if h, ok := v.(*hierarchyNode); ok {
		v = h.loc
	}
	switch v := v.(type) {
	case string:
		path = v
		if m.pickedRoot != "" {
			path = filepath.Join(m.pickedRoot, v)
		}
	case explorerItem:
		path = v.path
	case grepItem:
		path, line = v.path, v.line-1
	case recentItem:
		path, line = v.path, v.line
	case replaceItem:
		if v.file.b != nil {
			return bufferPreview(v.file.b, v.line)
		}
		path, line = v.file.path, v.line
	case changedItem:
		if p := m.diffPreview(v.path); p != nil {
			return p
		}
		if v.deleted {
			return &preview{title: v.path, note: "deleted"}
		}
		path = v.path
	case locationItem:
		path = hlsp.Path(v.loc.URI)
		line = int(v.loc.Range.Start.Line)
		if path == "" {
			if b := m.bufferOfURI(v.loc.URI); b != nil {
				return bufferPreview(b, line)
			}
			return nil
		}
	case unresolvedSymbol:
		path = hlsp.Path(v.sym.Location.URI)
	case askChoice:
		if len(m.asks) == 0 {
			return nil
		}
		q := m.asks[0]
		if q.perm != nil {
			return permissionPreview(q.perm)
		}
		if q.about == "" && (int(v) >= len(q.notes) || q.notes[v] == "") {
			return nil
		}
		lines := strings.Split(q.about, "\n")
		if int(v) < len(q.notes) && q.notes[v] != "" {
			lines = append(lines, "", q.notes[v])
		}
		return &preview{title: "question", lines: lines, line: -1}
	case *buffer:
		return bufferPreview(v, v.ed.Text().ByteToLine(v.ed.Selection().PrimaryRange().Head))
	case jumpItem:
		b, _ := v.j.Doc.(*buffer)
		if b == nil {
			return nil
		}
		t := b.ed.Text()
		return bufferPreview(b, t.ByteToLine(min(v.j.Sel.PrimaryRange().Head, t.Len())))
	default:
		return nil
	}
	if path == "" {
		return nil
	}
	if b := m.bufferOf(path); b != nil { // what is open shows as edited
		return bufferPreview(b, line)
	}
	p := m.filePreview(path)
	if p.note == "" && p.lines == nil {
		cp := *p
		cp.line, cp.of = line, p
		return &cp
	}
	return p
}

func bufferPreview(b *buffer, line int) *preview {
	t := b.ed.Text()
	return &preview{title: b.name(), text: t, hl: b.hl.Spans, line: line}
}

// filePreview reads a file or lists a folder, once per picker.
func (m *Model) filePreview(path string) *preview {
	if p, ok := m.previews[path]; ok {
		return p
	}
	if m.previews == nil {
		m.previews = previewCache{}
	}
	p := &preview{title: displayPath(path), line: -1}
	m.previews[path] = p
	info, err := os.Stat(path)
	switch {
	case err != nil:
		p.note = err.Error()
	case info.IsDir():
		entries, err := os.ReadDir(path)
		if err != nil {
			p.note = err.Error()
			break
		}
		sort.SliceStable(entries, func(i, j int) bool {
			if di, dj := entries[i].IsDir(), entries[j].IsDir(); di != dj {
				return di
			}
			return entries[i].Name() < entries[j].Name()
		})
		p.lines = []string{}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			p.lines = append(p.lines, name)
		}
		if len(p.lines) == 0 {
			p.note = "empty folder"
		}
	case !info.Mode().IsRegular():
		p.note = "a pipe or device" // which reading would wait on or never end
	default:
		f, err := os.Open(path)
		if err != nil {
			p.note = err.Error()
			break
		}
		buf := make([]byte, previewMaxBytes)
		n, _ := f.Read(buf)
		f.Close()
		data := buf[:n]
		s, enc := decode(data, "") // UTF-16 by its byte order mark, which has zero bytes
		if enc == encUTF8 && bytes.IndexByte(data, 0) >= 0 {
			p.note = "binary file"
			break
		}
		if info.Size() > previewMaxBytes {
			// keep whole lines only
			if i := strings.LastIndexByte(s, '\n'); i >= 0 {
				s = s[:i+1]
			}
		}
		p.text = text.NewRope(s)
		p.lexPath = path // highlighting a large file takes a while
	}
	return p
}

// syncPreviewLex highlights the text of the preview the picker shows in
// the background, one preview at a time: moving quickly through the
// files of a picker neither waits for highlighting nor starts it for
// every file passed.
func (m *Model) syncPreviewLex() tea.Cmd {
	if m.picker == nil || m.previewLexing {
		return nil
	}
	it, ok := m.picker.Selected()
	if !ok {
		return nil
	}
	p := m.previewOf(it.Value)
	if p != nil && p.of != nil {
		p = p.of
	}
	if p == nil || p.lexPath == "" {
		return nil
	}
	path, s := p.lexPath, p.text.String()
	p.lexPath = "" // asked for once
	m.previewLexing = true
	return func() tea.Msg {
		var spans []syntax.Span
		if l := syntax.Lexer(path, s); l != nil {
			if h, err := syntax.Lex(l, s, 0); err == nil {
				spans = h.Spans
			}
		}
		return previewLexed{p, spans}
	}
}

// previewLexed is a preview's highlighting.
type previewLexed struct {
	p     *preview
	spans []syntax.Span
}

func (m *Model) previewLexedDone(msg previewLexed) {
	msg.p.hl = msg.spans
	m.previewLexing = false
}

// renderPreview draws a preview as a box of the given outer size, its
// marked line in the middle when it can be.
func (m *Model) renderPreview(p *preview, width, height int) string {
	inner, rows := max(width-4, 1), max(height-3, 1) // border, padding, title
	var out []string
	title := text.FitEnd(p.title, inner)
	out = append(out, styleGutter.Render(title))
	switch {
	case p.note != "":
		out = append(out, styleGutter.Render(text.VisibleControls(p.note)))
	case p.lines != nil:
		for i, l := range p.lines {
			if i == rows {
				out = append(out, styleGutter.Render(fmt.Sprintf("… %d more", len(p.lines)-rows+1)))
				out = out[:rows+1]
				break
			}
			l = cutWidth(text.VisibleControls(l), inner)
			if p.diff {
				switch {
				case strings.HasPrefix(l, "+"):
					l = styleAdded.Render(l)
				case strings.HasPrefix(l, "-"):
					l = styleDeleted.Render(l)
				case strings.HasPrefix(l, "@@"):
					l = stylePopupKey.Render(l)
				}
			}
			out = append(out, l)
		}
	default:
		n := p.text.LenLines()
		if n > 0 && p.text.LineStart(n-1) == p.text.Len() {
			n-- // no empty line after the last newline
		}
		first := 0
		if p.line >= 0 {
			first = max(min(p.line-rows/2, n-rows), 0)
		}
		for l := first; l < n && l < first+rows; l++ {
			out = append(out, m.previewLine(p, l, inner))
		}
	}
	for len(out) < rows+1 {
		out = append(out, "")
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(styleGutter.GetForeground()).
		Padding(0, 1).Width(width)
	return box.Render(strings.Join(out, "\n"))
}

// previewLine draws a line of a preview with its classes, tabs as
// spaces, cut to width; the marked line has the selection's background.
func (m *Model) previewLine(p *preview, l, width int) string {
	t := p.text
	from, to := t.LineStart(l), t.Len()
	if l+1 < t.LenLines() {
		to = t.LineStart(l + 1)
	}
	line := strings.TrimRight(t.Slice(from, to), "\r\n")
	layer := layerPlain
	if l == p.line {
		layer = layerSelection
	}
	// The spans of this line, in order (they are sorted by start).
	i := sort.Search(len(p.hl), func(i int) bool { return p.hl[i].To > from })
	var b strings.Builder
	w, pos := 0, from
	for _, r := range line {
		class := syntax.None
		for i < len(p.hl) && p.hl[i].To <= pos {
			i++
		}
		if i < len(p.hl) && p.hl[i].From <= pos {
			class = p.hl[i].Class
		}
		s := text.VisibleControls(string(r))
		if r == '\t' {
			s = strings.Repeat(" ", 4-w%4)
		}
		rw := uniseg.StringWidth(s)
		if w+rw > width {
			break
		}
		b.WriteString(cellStyles[layer][class].Render(s))
		w += rw
		pos += len(string(r))
	}
	if layer == layerSelection && w < width {
		b.WriteString(cellStyles[layer][syntax.None].Render(strings.Repeat(" ", width-w)))
	}
	return b.String()
}

// cutWidth cuts s to a display width.
func cutWidth(s string, width int) string {
	w := 0
	for i, r := range s {
		rw := uniseg.StringWidth(string(r))
		if w+rw > width {
			return s[:i]
		}
		w += rw
	}
	return s
}

// diffPreview is a changed file's diff against HEAD, staged and unstaged
// changes alike, without git's file header; nil when git shows none (a
// file it does not track). Read once per picker.
func (m *Model) diffPreview(path string) *preview {
	if p, ok := m.previews["diff:"+path]; ok {
		return p
	}
	return diffPending(path) // syncDiffPreview reads it
}

func diffPending(path string) *preview {
	return &preview{title: displayPath(path) + " (changes)", note: "reading the changes", line: -1}
}

// syncDiffPreview has git report the changes of the changed file the
// picker selects, in the background: drawing the picker never waits for
// git, which in a large repository may take a while.
func (m *Model) syncDiffPreview() tea.Cmd {
	if m.picker == nil {
		return nil
	}
	if m.previewsOf != m.picker {
		m.previews, m.previewsOf = nil, m.picker
	}
	it, ok := m.picker.Selected()
	if !ok {
		return nil
	}
	v, ok := it.Value.(changedItem)
	key := "diff:" + v.path
	if _, read := m.previews[key]; !ok || read {
		return nil
	}
	if m.previews == nil {
		m.previews = previewCache{}
	}
	m.previews[key] = diffPending(v.path) // asked for once
	pk, path := m.picker, v.path
	return func() tea.Msg { return diffRead{pk, key, readDiff(path)} }
}

// diffRead is git's report of a file's changes, for the picker pk.
type diffRead struct {
	pk  *picker.Picker
	key string
	p   *preview
}

func (m *Model) diffReadDone(msg diffRead) {
	if msg.pk == m.previewsOf && m.previews != nil {
		m.previews[msg.key] = msg.p
	}
}

// readDiff is the preview of path's changes since the last commit, nil
// when git reports none.
func readDiff(path string) *preview {
	var p *preview
	cmd := exec.Command("git", "-C", filepath.Dir(path), "diff", "--no-color", "--no-ext-diff", "HEAD", "--", filepath.Base(path))
	literalPaths(cmd)
	out, err := cmd.Output()
	if err == nil && len(out) > 0 {
		var lines []string
		header := true
		for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
			if strings.HasPrefix(l, "@@") {
				header = false
			}
			if !header {
				lines = append(lines, strings.ReplaceAll(l, "\t", "    "))
			}
		}
		if len(lines) > 0 {
			p = &preview{title: displayPath(path) + " (changes)", lines: lines, line: -1, diff: true}
		}
	}
	return p
}
