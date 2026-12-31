package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/hang-editor/hang/internal/agent"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/keys"
	"github.com/hang-editor/hang/internal/ui/picker"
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
	case "files_here":
		dir := m.opts.Root
		if m.b.path != "" {
			dir = filepath.Dir(m.b.path)
		}
		return m.filePicker(dir)
	case "file-tree":
		m.toggleTree()
	case "explorer":
		root := m.opts.Root
		if root == "" {
			root, _ = os.Getwd()
		}
		return m.fileExplorer(root)
	case "explorer_here":
		dir := m.opts.Root
		if m.b.path != "" {
			dir = filepath.Dir(m.b.path)
		} else if dir == "" {
			dir, _ = os.Getwd()
		}
		return m.fileExplorer(dir)
	case "jumps":
		m.jumplistPicker()
	case "global-search":
		m.picker, m.pickerKind = picker.New("Global search"), kind
		m.picker.Unfiltered = true
		m.searchQuery = ""
	case "changed_files":
		m.picker, m.pickerKind = picker.New("Changed files (alt+s stages or unstages)"), kind
		m.picker.Loading = true
		root := m.opts.Root
		return func() tea.Msg { return changedFiles(root) }
	case "recent":
		m.recentFilePicker()
	case "commands":
		m.commandPalette()
	case "last":
		if m.lastPicker.p == nil {
			m.fail("no last picker")
			return nil
		}
		m.picker, m.pickerKind, m.pickedRoot = m.lastPicker.p, m.lastPicker.kind, m.lastPicker.root
	default:
		return m.lspPicker(kind)
	}
	return nil
}

type lastPicker struct {
	p          *picker.Picker
	kind, root string
}

// closePicker closes the picker, keeping it for space ' (but not a
// server's question, which is answered once).
func (m *Model) closePicker() {
	if m.picker != nil && m.pickerKind != "ask" {
		m.lastPicker = lastPicker{m.picker, m.pickerKind, m.pickedRoot}
	}
	m.picker = nil
}

// jumpItem is a jump of the window's jump list.
type jumpItem struct{ j editor.Jump }

// jumplistPicker lists the window's jumps, newest first, as Helix's
// jumplist-picker.
func (m *Model) jumplistPicker() {
	m.picker, m.pickerKind = picker.New("Jumplist"), "jumps"
	m.picker.Ordered = true
	jumps := m.b.ed.Jumps.All()
	items := make([]picker.Item, 0, len(jumps))
	for i := len(jumps) - 1; i >= 0; i-- {
		j := jumps[i]
		b, _ := j.Doc.(*buffer)
		if b == nil || m.bufferIndex(b) < 0 {
			continue
		}
		t := b.ed.Text()
		r := j.Sel.PrimaryRange()
		pos := min(r.Cursor(t), t.Len())
		line := t.ByteToLine(pos)
		label := fmt.Sprintf("%s:%d  %s", b.name(), line+1, strings.TrimSpace(t.Slice(t.LineStart(line), t.LineEnd(line))))
		items = append(items, picker.Item{Label: label, Value: jumpItem{j}})
	}
	m.picker.SetItems(items)
}

// commandItem is a command of the palette.
type commandItem struct{ cmd keys.Command }

// commandPalette lists every built-in command with its help, as Helix's
// command-palette; choosing one runs it.
// typedItem is a : command in the command palette.
type typedItem struct{ doc commandDoc }

func (m *Model) commandPalette() {
	m.picker, m.pickerKind = picker.New("Commands"), "commands"
	bound := keysOf(m.b.ed.Mode().Keys)
	var items []picker.Item
	var rows [][]string
	for _, name := range editor.CommandNames() {
		if _, typed := typableCommands[name]; typed {
			continue // listed with the : commands, under the same name
		}
		c, _ := editor.CommandByName(name)
		help := ""
		switch c := c.(type) {
		case *editor.Motion:
			help = c.Help
		case *editor.Action:
			help = c.Help
		}
		keys := ""
		if ks := bound[c]; len(ks) > 0 {
			keys = "(" + strings.Join(ks, ", ") + ")"
		}
		rows = append(rows, []string{name, help, keys})
		items = append(items, picker.Item{Value: commandItem{c}})
	}
	// The : commands, under their main names, with what they take.
	for _, g := range commandDocs {
		for _, d := range g.commands {
			name := ":" + d.names[0]
			if d.args != "" {
				name += " " + d.args
			}
			rows = append(rows, []string{name, d.help, ""})
			items = append(items, picker.Item{Value: typedItem{d}})
		}
	}
	// The config's own commands, with their fields as what they take.
	own := make([]string, 0, len(m.pluginCommands))
	for name := range m.pluginCommands {
		own = append(own, name)
	}
	sort.Strings(own)
	for _, name := range own {
		pc := m.pluginCommands[name]
		d := commandDoc{names: []string{name}, args: strings.Join(pc.Fields, " "), help: pc.Help}
		label := ":" + name
		if d.args != "" {
			label += " " + d.args
		}
		rows = append(rows, []string{label, d.help, ""})
		items = append(items, picker.Item{Value: typedItem{d}})
	}
	for i, label := range picker.Columns(rows) {
		items[i].Label = label
	}
	m.picker.SetItems(items)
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
	// The folders holding the files are items too, after them: their
	// preview lists what they hold, and choosing one browses it.
	items := make([]picker.Item, 0, len(msg.files)*5/4)
	dirs := map[string]bool{}
	var order []string
	for _, f := range msg.files {
		items = append(items, picker.Item{Label: f, Value: f})
		for d := filepath.ToSlash(filepath.Dir(filepath.FromSlash(f))); d != "." && d != "/" && !dirs[d]; d = filepath.ToSlash(filepath.Dir(filepath.FromSlash(d))) {
			dirs[d] = true
			order = append(order, d)
		}
	}
	sort.Strings(order)
	for _, d := range order {
		items = append(items, picker.Item{Label: d + "/", Value: d + "/"})
	}
	m.picker.SetItems(items)
}

func (m *Model) pickerKey(k string) tea.Cmd {
	// A question of a server waits for the picker to close.
	defer m.showAsk()
	if k == "backspace" && m.pickerKind == "explorer" && m.picker.Query() == "" {
		if it, ok := m.explorerParent(); ok {
			m.closePicker()
			return m.fileExplorer(it)
		}
		return nil
	}
	if k == "alt+s" && m.pickerKind == "changed_files" {
		return m.toggleStaged()
	}
	if k == "alt+r" && m.pickerKind == "global-search" {
		m.replaceFromSearch()
		return nil
	}
	switch m.picker.Key(k) {
	case picker.Expand:
		if it, ok := m.picker.Selected(); ok {
			if h, ok := it.Value.(*hierarchyNode); ok {
				return m.expandHierarchy(h)
			}
			if v, ok := it.Value.(*variableNode); ok {
				return expandVariable(v)
			}
			if c, ok := it.Value.(*pickChoice); ok {
				return m.expandChoice(c)
			}
		}
	case picker.Stay:
		return tea.Batch(m.workspaceSymbolQuery(), m.globalSearchQuery())
	case picker.Close:
		if m.pickerKind == "ask" {
			m.answer(-1)
		}
		m.closePicker()
	case picker.Choose:
		if m.pickerKind == "ask" && len(m.asks) > 0 && m.asks[0].answers != nil {
			m.answerField()
			return nil
		}
		if m.pickerKind == "replace" {
			checked := m.picker.Checked()
			m.closePicker()
			m.applyReplace(checked)
			return nil
		}
		item, _ := m.picker.Selected()
		last, kind := m.picker, m.pickerKind
		m.closePicker()
		if h, ok := item.Value.(*hierarchyNode); ok {
			item.Value = h.loc
		}
		switch v := item.Value.(type) {
		case explorerItem:
			if v.dir {
				return m.fileExplorer(v.path)
			}
			b, err := m.openFile(v.path)
			if err != nil {
				m.fail(err.Error())
				return nil
			}
			m.show(b)
		case grepItem:
			_, err := m.openTarget(nil, fmt.Sprintf("%s:%d:%d", v.path, v.line, v.col), "")
			if err != nil {
				m.fail(err.Error())
			}
			m.scroll()
		case recentItem:
			b, err := m.openFile(v.path)
			if err != nil {
				m.fail(err.Error())
				return nil
			}
			m.show(b)
		case changedItem:
			if v.deleted {
				m.fail(v.path + " was deleted")
				return nil
			}
			b, err := m.openFile(v.path)
			if err != nil {
				m.fail(err.Error())
				return nil
			}
			m.show(b)
		case jumpItem:
			b, _ := v.j.Doc.(*buffer)
			if b == nil || m.bufferIndex(b) < 0 {
				m.fail("that buffer is closed")
				return nil
			}
			m.b.ed.PushJump()
			m.showOnly(b)
			b.ed.RestoreJump(v.j)
		case commandItem:
			m.b.ed.Execute(v.cmd, editor.Ctx{})
			return m.effects()
		case typedItem:
			name := v.doc.names[0]
			if v.doc.args == "" {
				return m.runCommand(name)
			}
			// It takes arguments: the prompt starts with its name.
			m.b.ed.Execute(editor.CommandMode, editor.Ctx{})
			m.b.ed.PromptInsert(name + " ")
			return nil
		case *buffer:
			m.show(v)
		case locationItem:
			return m.jumpTo(v.loc, v.enc)
		case breakpointItem:
			m.goToBreakpoint(v)
		case *pickChoice:
			return m.callPlugin(editor.CallPlugin{Plugin: v.run, Ctx: editor.Ctx{Count: 1}})
		case unresolvedSymbol:
			return m.resolveSymbol(v)
		case presentationItem:
			m.applyPresentation(v)
		case actionItem:
			return m.runAction(v)
		case lensItem:
			return m.executeLens(v.l)
		case workspaceCommand:
			return m.runWorkspaceCommand(v)
		case frameItem:
			return m.chooseFrame(v)
		case threadItem:
			return m.chooseThread(v)
		case *variableNode:
			// Choosing a variable opens or closes it; the tree stays.
			m.picker, m.pickerKind = last, kind
			if m.picker.Key("right") == picker.Expand {
				return expandVariable(v)
			}
		case runnableItem:
			return m.runRunnable([]json.RawMessage{v.raw})
		case askChoice:
			m.answer(int(v))
		case agentSettingItem:
			m.closePicker()
			return m.agentSet(string(v), "")
		case agentValueItem:
			m.closePicker()
			if m.agent != nil && m.agent.sess != nil {
				return m.setAgentSetting(m.agent, v.setting, v.value)
			}
			return nil
		case agentPastItem:
			m.closePicker()
			return m.loadAgentSession(agent.Past(v))
		case agentCommandItem:
			m.closePicker()
			m.b.ed.Execute(editor.CommandMode, editor.Ctx{})
			m.b.ed.PromptInsert("agent /" + string(v) + " ")
			return nil
		case agentModeItem:
			m.closePicker()
			if m.agent != nil && m.agent.sess != nil {
				return m.setAgentMode(m.agent, string(v))
			}
			return nil
		case agentItem:
			m.closePicker()
			return m.pickAgent(agent.Config(v))
		case string:
			path := v
			if m.pickedRoot != "" {
				path = filepath.Join(m.pickedRoot, v)
			}
			if strings.HasSuffix(v, "/") { // a folder: browse it
				return m.fileExplorer(path)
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
	// -z gives names as they are; without it git quotes names with
	// accents, spaces or quotes, as "caf\303\251.txt".
	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil {
		var files []string
		if s := strings.TrimSuffix(string(out), "\x00"); s != "" {
			files = strings.Split(s, "\x00")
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

// explorerItem is an entry of the file explorer.
type explorerItem struct {
	path string
	dir  bool
}

// fileExplorer lists dir's entries, folders first, with .. on top, as
// Helix's file-explorer; choosing a folder lists it instead.
func (m *Model) fileExplorer(dir string) tea.Cmd {
	dir, _ = filepath.Abs(dir)
	entries, err := readDir(dir)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	var items []picker.Item
	if parent := filepath.Dir(dir); parent != dir {
		items = append(items, picker.Item{Label: "../", Value: explorerItem{parent, true}})
	}
	for _, e := range entries {
		path, isDir := e.path, e.dir
		label := e.name
		if isDir {
			label += "/"
		}
		items = append(items, picker.Item{Label: label, Value: explorerItem{path, isDir}})
	}
	m.picker, m.pickerKind = picker.New(displayPath(dir)), "explorer"
	m.picker.Ordered = true
	m.picker.SetItems(items)
	return nil
}

// keysOf lists the key sequences bound to each command in k (and the
// keymaps it inherits), shortest first, as the command palette shows them.
func keysOf(k *keys.Keymap) map[keys.Command][]string {
	out := map[keys.Command][]string{}
	seen := map[string]bool{}
	var walk func(prefix string, k *keys.Keymap, inherit bool)
	walk = func(prefix string, k *keys.Keymap, inherit bool) {
		for m := k; m != nil; m = m.Parent {
			for _, e := range m.Entries() {
				seq := prefix + e.Key
				if seen[seq] {
					continue // overridden by a nearer keymap
				}
				seen[seq] = true
				if e.Binding.Submap != nil {
					walk(seq+" ", e.Binding.Submap, false)
				} else if e.Binding.Command != nil {
					out[e.Binding.Command] = append(out[e.Binding.Command], seq)
				}
			}
			if !inherit {
				break
			}
		}
	}
	walk("", k, true)
	for c, ks := range out {
		sort.SliceStable(ks, func(i, j int) bool { return len(ks[i]) < len(ks[j]) })
		out[c] = ks
	}
	return out
}

// explorerParent is the folder above the one the explorer shows, from
// its "../" item.
func (m *Model) explorerParent() (string, bool) {
	if it, ok := m.picker.ItemAt(0); ok {
		if e, ok := it.Value.(explorerItem); ok && it.Label == "../" {
			return e.path, true
		}
	}
	return "", false
}
