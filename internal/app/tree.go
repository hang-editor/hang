package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
	var ignored map[string]bool
	if !t.showIgnored {
		ignored = gitIgnored(t.root)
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
	out = append(out, stylePopupTitle.Render(pad(cut(title, treeWidth), treeWidth)))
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
		label := pad(cut(" "+strings.Repeat("  ", r.depth)+mark+r.name, treeWidth), treeWidth)
		style := &stylePlain
		switch {
		case i == t.cursor && t.focused:
			style = &styleMenuSelected
		case r.path == shown && m.b.path != "":
			style = &styleSelection
		case r.dir:
			style = &stylePopupKey
		}
		out = append(out, style.Render(label))
	}
	for len(out) < height {
		out = append(out, strings.Repeat(" ", treeWidth))
	}
	return out
}

// cut shortens s to width columns, ending in … when it is longer.
func cut(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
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
	if !m.treeShown() {
		return false
	}
	if ev.X >= treeWidth || ev.Y >= m.height-1 {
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
