package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
)

// treeWidth is the file tree's width, without its border.
const treeWidth = 30

// fileTree is the file tree beside the windows (space t): the workspace's
// folders, those opened listed below them.
type fileTree struct {
	root string
	open map[string]bool
	rows []treeRow
	// cursor is the selected row, top the first one shown.
	cursor, top int
	// focused sends keys to the tree; space waits for a t to hide it.
	focused, space bool
	// revealed is the file the tree last showed as the buffer's.
	revealed string
	// showIgnored lists what git ignores too (I).
	showIgnored bool
	// input is the name being typed for a, r or d, nil otherwise.
	input *treeInput
	// status is git's view of changed paths: 'M' modified, 'A' added or
	// untracked, 'D' deleted, and '•' for a folder holding changes.
	status map[string]rune
	// ignored is what git ignores below root. Both are read when the
	// tree is first built; after that, gitStale asks syncTreeGit to read
	// them again in the background, which git in a large repository may
	// take seconds for, and gitLoading is set while it does.
	ignored                       map[string]bool
	gitRead, gitStale, gitLoading bool
}

// gitChanged rebuilds the tree, and has its git marks read again: a file
// was written, staged, created, renamed or deleted.
func (t *fileTree) gitChanged() {
	t.gitStale = true
	t.build()
}

// treeGit is what git reported for a tree's root.
type treeGit struct {
	root    string
	ignored map[string]bool
	status  map[string]rune
}

// syncTreeGit reads the tree's git marks again when they are stale, in
// the background.
func (m *Model) syncTreeGit() tea.Cmd {
	t := m.tree
	if t == nil || !t.gitStale || t.gitLoading {
		return nil
	}
	t.gitStale, t.gitLoading = false, true
	root := t.root
	return func() tea.Msg { return treeGit{root, gitIgnored(root), gitStatus(root)} }
}

// treeGitRead takes what git reported, if the tree still shows its root.
func (m *Model) treeGitRead(msg treeGit) {
	if m.tree == nil || m.tree.root != msg.root {
		return
	}
	m.tree.ignored, m.tree.status, m.tree.gitLoading = msg.ignored, msg.status, false
	m.tree.build()
}

// treeInput is the tree's last row while it asks for a name (a new entry,
// a rename) or a confirmation (a deletion).
type treeInput struct {
	kind string // "add", "rename" or "delete"
	text []rune
	row  treeRow
}

type treeRow struct {
	path, name string
	depth      int
	dir        bool
}

// dirEntry is one entry of a folder, a symlink to a folder counting as
// one.
type dirEntry struct {
	name, path string
	dir        bool
}

// readDir lists a folder, folders first, then by name.
func readDir(dir string) ([]dirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]dirEntry, 0, len(entries))
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(path); err == nil {
				isDir = info.IsDir()
			}
		}
		out = append(out, dirEntry{e.Name(), path, isDir})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].dir != out[j].dir {
			return out[i].dir
		}
		return out[i].name < out[j].name
	})
	return out, nil
}

// toggleTree is space t: it shows the tree and moves the focus into it;
// from the tree it hides it, and from a window beside it it focuses it.
func (m *Model) toggleTree() {
	switch {
	case m.tree == nil:
		root := m.opts.Root
		if root == "" {
			root, _ = os.Getwd()
		}
		root, _ = filepath.Abs(root)
		m.tree = &fileTree{root: root, open: map[string]bool{root: true}}
		m.revealInTree()
		m.tree.focused = true
	case m.tree.focused:
		m.tree = nil
	default:
		m.tree.focused = true
	}
}

// buildTree lists the tree's rows: the opened folders' entries below
// them, without .git.
func (t *fileTree) build() {
	t.rows = t.rows[:0]
	if !t.gitRead { // the first time, before showing the tree
		t.ignored, t.status, t.gitRead = gitIgnored(t.root), gitStatus(t.root), true
	}
	var ignored map[string]bool
	if !t.showIgnored {
		ignored = t.ignored
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := readDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.name == ".git" || ignored[e.path] {
				continue
			}
			t.rows = append(t.rows, treeRow{e.path, e.name, depth, e.dir})
			if e.dir && t.open[e.path] {
				walk(e.path, depth+1)
			}
		}
	}
	walk(t.root, 0)
	t.cursor = min(t.cursor, max(len(t.rows)-1, 0))
}

// revealInTree opens the folders above the shown buffer's file and, unless
// the tree has the focus, selects it.
func (m *Model) revealInTree() {
	t := m.tree
	path := m.b.path
	if abs, err := filepath.Abs(path); err == nil && path != "" {
		path = abs
	}
	t.revealed = m.b.path
	if rel, err := filepath.Rel(t.root, path); err == nil && path != "" && !strings.HasPrefix(rel, "..") {
		for dir := filepath.Dir(path); len(dir) > len(t.root); dir = filepath.Dir(dir) {
			t.open[dir] = true
		}
	}
	t.build()
	if t.focused {
		return
	}
	for i, r := range t.rows {
		if r.path == path {
			t.cursor = i
		}
	}
}

// syncTree follows the shown buffer.
func (m *Model) syncTree() {
	if m.tree != nil && m.tree.revealed != m.b.path {
		m.revealInTree()
	}
}

// treeKey handles a key while the tree has the focus.
func (m *Model) treeKey(k string) tea.Cmd {
	t := m.tree
	if t.input != nil {
		return m.treeInputKey(k)
	}
	if t.space {
		t.space = false
		if k == "t" {
			m.tree = nil
		}
		return nil
	}
	var row *treeRow
	if t.cursor < len(t.rows) {
		row = &t.rows[t.cursor]
	}
	switch k {
	case "j", "down":
		t.cursor = min(t.cursor+1, max(len(t.rows)-1, 0))
	case "k", "up":
		t.cursor = max(t.cursor-1, 0)
	case "g":
		t.cursor = 0
	case "G", "end":
		t.cursor = max(len(t.rows)-1, 0)
	case "enter", "l", "right":
		switch {
		case row == nil:
		case row.dir:
			t.open[row.path] = !t.open[row.path] || k != "enter"
			t.build()
		default:
			b, err := m.openFile(row.path)
			if err != nil {
				m.fail(err.Error())
				return nil
			}
			m.show(b)
			t.revealed = b.path
			if k == "enter" {
				t.focused = false // to the file
			}
		}
	case "h", "left":
		switch {
		case row == nil:
		case row.dir && t.open[row.path]:
			delete(t.open, row.path)
			t.build()
		default:
			parent := filepath.Dir(row.path)
			for i, r := range t.rows {
				if r.path == parent {
					t.cursor = i
				}
			}
		}
	case "a", "r", "d":
		in := &treeInput{kind: map[string]string{"a": "add", "r": "rename", "d": "delete"}[k]}
		if row != nil {
			in.row = *row
		} else if k != "a" {
			return nil
		} else {
			in.row = treeRow{path: t.root, dir: true}
		}
		if k == "r" {
			in.text = []rune(row.name)
		}
		t.input = in
	case "I":
		t.showIgnored = !t.showIgnored
		t.build()
		if t.showIgnored {
			m.message = "The tree shows the files git ignores"
		} else {
			m.message = "The tree hides the files git ignores"
		}
	case "space":
		t.space = true
	case "esc":
		t.focused = false
	case "q":
		m.tree = nil
	}
	return nil
}

// renderTree draws the tree's rows for a height, each treeWidth wide.
func (m *Model) renderTree(height int) []string {
	t := m.tree
	if t.cursor < t.top {
		t.top = t.cursor
	}
	if t.cursor >= t.top+height-1 {
		t.top = t.cursor - height + 2
	}
	out := make([]string, 0, height)
	title := " " + filepath.Base(t.root)
	out = append(out, stylePopupTitle.Render(pad(text.Fit(title, treeWidth), treeWidth)))
	shown, _ := filepath.Abs(m.b.path)
	for i := t.top; i < len(t.rows) && len(out) < height; i++ {
		r := t.rows[i]
		mark := "  "
		if r.dir {
			mark = "▸ "
			if t.open[r.path] {
				mark = "▾ "
			}
		}
		status := t.status[r.path]
		flag := " "
		if status != 0 {
			flag = string(status)
		}
		label := pad(text.Fit(" "+strings.Repeat("  ", r.depth)+mark+r.name, treeWidth-2), treeWidth-2) + flag + " "
		style := &stylePlain
		switch {
		case i == t.cursor && t.focused:
			style = &styleMenuSelected
		case r.path == shown && m.b.path != "":
			style = &styleSelection
		case status == 'A':
			style = &styleAdded
		case status == 'M' || status == 'D':
			style = &styleModified
		case r.dir:
			style = &stylePopupKey
		}
		out = append(out, style.Render(label))
	}
	for len(out) < height {
		out = append(out, strings.Repeat(" ", treeWidth))
	}
	if in := t.input; in != nil && height > 1 {
		var label string
		switch in.kind {
		case "add":
			label = " New: " + string(in.text) + "▏"
		case "rename":
			label = " Rename: " + string(in.text) + "▏"
		case "delete":
			label = " Delete " + in.row.name + "? y/n"
		}
		// The end of a long name shows, as in the prompt.
		label = text.FitEnd(label, treeWidth)
		out[height-1] = styleStatus.Render(pad(label, treeWidth))
	}
	return out
}

// treeShown reports whether the tree is drawn, which needs room beside
// the windows.
func (m *Model) treeShown() bool { return m.tree != nil && m.width > 2*treeWidth }

// treeMouse handles the mouse over the tree: a click selects a row and
// focuses the tree, opening a folder or closing it, and opening a file
// (which then has the focus); the wheel moves the selection. False
// leaves the event to the windows.
func (m *Model) treeMouse(msg tea.MouseMsg) bool {
	ev := msg.Mouse()
	if !m.treeShown() || ev.Y < m.top() {
		return false
	}
	ev.Y -= m.top()
	if ev.X >= treeWidth || ev.Y >= m.height-1-m.top() {
		if _, click := msg.(tea.MouseClickMsg); click {
			m.tree.focused = false // a click in a window focuses it
		}
		return false
	}
	t := m.tree
	switch msg.(type) {
	case tea.MouseClickMsg:
		if ev.Button != tea.MouseLeft || ev.Y == 0 { // the title
			return true
		}
		i := t.top + ev.Y - 1
		if i >= len(t.rows) {
			return true
		}
		t.cursor, t.focused = i, true
		m.treeKey("enter")
	case tea.MouseWheelMsg:
		switch ev.Button {
		case tea.MouseWheelUp:
			t.cursor = max(t.cursor-wheelLines, 0)
		case tea.MouseWheelDown:
			t.cursor = min(t.cursor+wheelLines, max(len(t.rows)-1, 0))
		}
	}
	return true
}

// gitIgnored returns the files and folders git ignores below root, by
// absolute path (a folder ignored as a whole once); nil outside git.
func gitIgnored(root string) map[string]bool {
	out, err := exec.Command("git", "-C", root, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z").Output()
	if err != nil {
		return nil
	}
	ignored := map[string]bool{}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel = strings.TrimSuffix(rel, "/"); rel != "" {
			ignored[filepath.Join(root, filepath.FromSlash(rel))] = true
		}
	}
	return ignored
}

// treeInputKey edits the tree's input row; enter (or y, to delete) acts.
func (m *Model) treeInputKey(k string) tea.Cmd {
	t := m.tree
	in := t.input
	if in.kind == "delete" {
		t.input = nil
		if k == "y" {
			return m.treeDelete(in.row)
		}
		return nil
	}
	switch k {
	case "esc", "ctrl+c":
		t.input = nil
	case "backspace":
		if len(in.text) > 0 {
			in.text = in.text[:len(in.text)-1]
		}
	case "space":
		in.text = append(in.text, ' ')
	case "enter":
		t.input = nil
		name := strings.TrimSpace(string(in.text))
		if name == "" {
			return nil
		}
		if in.kind == "add" {
			return m.treeAdd(in.row, name)
		}
		return m.treeRename(in.row, name)
	default:
		if r := []rune(k); len(r) == 1 {
			in.text = append(in.text, r[0])
		}
	}
	return nil
}

// treeSelect rebuilds the tree, opening the folders above path, and
// selects it.
func (t *fileTree) selectPath(path string) {
	for dir := filepath.Dir(path); len(dir) > len(t.root); dir = filepath.Dir(dir) {
		t.open[dir] = true
	}
	t.gitChanged() // a new or renamed entry
	for i, r := range t.rows {
		if r.path == path {
			t.cursor = i
		}
	}
}

// treeAdd creates name in the selected folder (or the selected file's):
// a folder when it ends in /, else a file, which opens. Language servers
// that ask are told first.
func (m *Model) treeAdd(row treeRow, name string) tea.Cmd {
	dir := row.path
	if !row.dir {
		dir = filepath.Dir(row.path)
	}
	path := filepath.Join(dir, filepath.FromSlash(name))
	if _, err := os.Stat(path); err == nil {
		m.fail(displayPath(path) + " exists")
		return nil
	}
	if strings.HasSuffix(name, "/") {
		if err := os.MkdirAll(path, 0o755); err != nil {
			m.fail(err.Error())
			return nil
		}
		m.tree.selectPath(path)
		m.message = "created " + displayPath(path) + "/"
		return nil
	}
	return m.willCreate([]string{path}, func() tea.Cmd {
		if err := createFile(path, hlsp.DocumentChange{}); err != nil {
			m.fail(err.Error())
			return nil
		}
		m.eachClient(func(c *hlsp.Client) { c.DidCreate(path) })
		m.filesChanged(hlsp.FileChange{Path: path, Type: lsp.Created})
		if m.tree != nil {
			m.tree.selectPath(path)
		}
		b, err := m.openFile(path)
		if err != nil {
			m.fail(err.Error())
			return nil
		}
		m.show(b)
		if m.tree != nil {
			m.tree.focused = false
		}
		m.message = "created " + displayPath(path)
		return nil
	})
}

// treeRename renames the selected entry within its folder (name may move
// it below); servers that ask update what refers to it first, and open
// buffers follow.
func (m *Model) treeRename(row treeRow, name string) tea.Cmd {
	to := filepath.Join(filepath.Dir(row.path), filepath.FromSlash(name))
	if to == row.path {
		return nil
	}
	if _, err := os.Stat(to); err == nil {
		m.fail(displayPath(to) + " exists")
		return nil
	}
	return m.willFiles(func(ctx context.Context, c *hlsp.Client, from string) (*hlsp.WorkspaceEdit, error) {
		return c.WillRename(ctx, from, to, row.dir)
	}, []string{row.path}, func() tea.Cmd {
		if err := m.renameFile(row.path, to, hlsp.DocumentChange{}); err != nil {
			m.fail("rename: " + err.Error())
			return nil
		}
		if m.tree != nil {
			if m.tree.open[row.path] {
				m.tree.open[to] = true
			}
			m.tree.selectPath(to)
		}
		m.message = "renamed to " + displayPath(to)
		return nil
	})
}

// treeDelete deletes the selected entry, a folder with what it holds, and
// closes the buffers of what it deleted.
func (m *Model) treeDelete(row treeRow) tea.Cmd {
	return m.willFiles(func(ctx context.Context, c *hlsp.Client, p string) (*hlsp.WorkspaceEdit, error) {
		return c.WillDelete(ctx, p, row.dir)
	}, []string{row.path}, func() tea.Cmd {
		if err := m.deleteFile(row.path, hlsp.DocumentChange{Recursive: row.dir}); err != nil {
			m.fail("delete: " + err.Error())
			return nil
		}
		if row.dir {
			prefix := row.path + string(filepath.Separator)
			for _, b := range slices.Clone(m.bufs) {
				if abs, _ := filepath.Abs(b.path); b.path != "" && strings.HasPrefix(abs, prefix) {
					m.on(b, func() { m.closeBuffer(true) })
				}
			}
		}
		if m.tree != nil {
			m.tree.gitChanged()
		}
		m.message = "deleted " + displayPath(row.path)
		return nil
	})
}

// gitStatus returns what git reports changed below root, by absolute
// path, with the folders between them and root marked '•'; nil outside
// git.
func gitStatus(root string) map[string]rune {
	top, err := exec.Command("git", "-C", root, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil
	}
	repo := strings.TrimSpace(string(top))
	out, err := exec.Command("git", "-C", repo, "status", "--porcelain=v1", "-z", "--untracked-files=all").Output()
	if err != nil {
		return nil
	}
	// git names the repository by its real path; the tree may not.
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root {
		if rel, err := filepath.Rel(real, repo); err == nil {
			repo = filepath.Join(root, rel)
		}
	}
	status := map[string]rune{}
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		e := fields[i]
		if len(e) < 4 {
			continue
		}
		x, y := e[0], e[1]
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++ // the old name follows
		}
		kind := 'M'
		switch {
		case x == '?' || x == 'A':
			kind = 'A'
		case x == 'D' || y == 'D':
			kind = 'D'
		}
		path := filepath.Join(repo, filepath.FromSlash(strings.TrimSuffix(e[3:], "/")))
		status[path] = kind
		for dir := filepath.Dir(path); len(dir) > len(root) && strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
			if _, ok := status[dir]; !ok {
				status[dir] = '•'
			}
		}
	}
	return status
}
