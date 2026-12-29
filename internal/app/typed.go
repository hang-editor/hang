package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// commandAliases are Helix's other names for commands runCommand knows.
var commandAliases = map[string]string{
	"bclose": "bc", "bclose!": "bc!", "bnext": "bn", "bprev": "bp", "hs": "sp",
	"vnew": "vsplit-new", "hnew": "hsplit-new", "n": "new",
	"ear": "earlier", "lat": "later", "g": "goto", "u": "update", "char": "character-info",
	"bco": "buffer-close-others", "bcloseother": "buffer-close-others",
	"bco!": "buffer-close-others!", "bcloseother!": "buffer-close-others!",
	"bca": "buffer-close-all", "bcloseall": "buffer-close-all",
	"bca!": "buffer-close-all!", "bcloseall!": "buffer-close-all!",
	"w!": "write!", "wq!": "write-quit!", "x!": "write-quit!", "wa!": "write-all!",
	"wqa!": "write-quit-all!", "xa!": "write-quit-all!", "cq": "cquit", "cq!": "cquit!",
	"cd": "change-current-directory", "pwd": "show-directory",
}

// ExitCode is the status the program asked to exit with (:cquit).
func (m *Model) ExitCode() int { return m.exitCode }

// typedCommand runs the typable commands that runCommand does not; false
// if name is none of them.
func (m *Model) typedCommand(name string, args []string) (tea.Cmd, bool) {
	if canonical, ok := commandAliases[name]; ok {
		return m.runCommand(strings.Join(append([]string{canonical}, args...), " ")), true
	}
	arg := strings.Join(args, " ")
	switch name {
	case "new":
		m.show(m.addBuffer("", ""))
	case "vsplit-new", "hsplit-new":
		m.windowCommand(map[string]string{"vsplit-new": "vsplit_new", "hsplit-new": "hsplit_new"}[name])
	case "buffer-close-others", "buffer-close-others!", "buffer-close-all", "buffer-close-all!":
		m.closeBuffers(strings.HasPrefix(name, "buffer-close-all"), strings.HasSuffix(name, "!"))
	case "write!", "write-quit!", "write-all!", "write-quit-all!":
		return m.forcedWrite(name, args), true
	case "cquit", "cquit!":
		code := 1
		if arg != "" {
			n, err := strconv.Atoi(arg)
			if err != nil {
				m.fail(":cquit takes an exit code")
				return nil, true
			}
			code = n
		}
		if name == "cquit" && !m.checkUnsaved() {
			return nil, true
		}
		for _, b := range m.bufs {
			m.dropRecovery(b)
		}
		m.exitCode = code
		return m.quit(), true
	case "earlier", "later":
		n := 1
		if arg != "" {
			v, err := strconv.Atoi(arg)
			if err != nil || v < 1 {
				m.fail(":" + name + " takes a number of steps (time periods are not supported)")
				return nil, true
			}
			n = v
		}
		if name == "earlier" {
			m.b.ed.Earlier(n)
		} else {
			m.b.ed.Later(n)
		}
		m.editorMessage()
	case "goto":
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 {
			m.fail(":goto takes a line number")
			return nil, true
		}
		t := m.b.ed.Text()
		m.b.ed.PushJump()
		pos := t.LineStart(min(n-1, max(t.LenLines()-1, 0)))
		m.b.ed.SetSelection(text.Single(pos, pos))
	case "echo":
		m.message = arg
	case "noop":
	case "redraw":
		return tea.ClearScreen, true
	case "show-directory":
		dir, err := os.Getwd()
		if err != nil {
			m.fail(err.Error())
			return nil, true
		}
		m.message = "Current working directory is " + dir
	case "change-current-directory":
		dir := arg
		if dir == "" {
			dir = "~"
		}
		if dir == "~" || strings.HasPrefix(dir, "~/") {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, dir[1:])
		}
		if err := os.Chdir(dir); err != nil {
			m.fail("couldn't change the directory: " + err.Error())
			return nil, true
		}
		wd, _ := os.Getwd()
		if m.opts.Root != "" {
			m.opts.Root = wd
		}
		m.message = "Current working directory is now " + wd
	case "update":
		if !m.b.ed.Modified(m.b.saved) {
			return nil, true
		}
		return m.runCommand("write"), true
	case "character-info":
		m.characterInfo()
	case "encoding":
		if arg != "" && !strings.EqualFold(strings.ReplaceAll(arg, "-", ""), "utf8") {
			m.fail("only utf-8 is supported")
			return nil, true
		}
		m.message = "utf-8"
	default:
		return nil, false
	}
	return nil, true
}

// closeBuffers closes every buffer (all) or every one but the shown one,
// refusing unsaved changes unless forced, as Helix's buffer-close-others
// and buffer-close-all.
func (m *Model) closeBuffers(all, force bool) {
	var targets []*buffer
	var unsaved []string
	for _, b := range m.bufs {
		if b == m.b && !all {
			continue
		}
		if !force && b.ed.Modified(b.saved) {
			unsaved = append(unsaved, b.name())
			continue
		}
		targets = append(targets, b)
	}
	if len(unsaved) > 0 {
		m.fail(fmt.Sprintf("%d unsaved buffer(s) remaining: %s", len(unsaved), strings.Join(unsaved, ", ")))
		return
	}
	for _, b := range targets {
		m.on(b, func() { m.closeBuffer(true) })
	}
}

// forcedWrite is :w! and the like: missing folders are created, and the
// quitting ones quit whatever other buffers hold.
func (m *Model) forcedWrite(name string, args []string) tea.Cmd {
	mkdirs := func(bs []*buffer) {
		for _, b := range bs {
			path := b.path
			if b == m.b && len(args) > 0 {
				path = args[0]
			}
			if path != "" {
				_ = os.MkdirAll(filepath.Dir(path), 0o755)
			}
		}
	}
	switch name {
	case "write!":
		mkdirs([]*buffer{m.b})
		return m.runCommand(strings.Join(append([]string{"write"}, args...), " "))
	case "write-all!":
		mkdirs(m.modified())
		return m.runCommand("write-all")
	case "write-quit!":
		mkdirs([]*buffer{m.b})
		b := m.b
		return m.willCreate(m.newFiles(b, args), func() tea.Cmd {
			return m.beforeWrite([]*buffer{b}, func() tea.Cmd {
				ok := false
				m.on(b, func() { ok = m.write(args) })
				if !ok {
					return nil
				}
				return m.runCommand("quit!")
			})
		})
	default: // write-quit-all!
		mkdirs(m.modified())
		return m.willCreate(m.newFiles(nil, nil), func() tea.Cmd {
			return m.beforeWrite(m.modified(), func() tea.Cmd {
				if m.writeAll() {
					return m.runCommand("quit-all!")
				}
				return nil
			})
		})
	}
}

// characterInfo describes the character under the primary cursor, as
// Helix's :character-info.
func (m *Model) characterInfo() {
	t := m.b.ed.Text()
	pos := m.b.ed.Selection().PrimaryRange().Cursor(t)
	end := text.NextGraphemeBoundary(t, pos)
	g := t.Slice(pos, end)
	if g == "" {
		m.message = "EOF"
		return
	}
	var parts []string
	for _, r := range g {
		parts = append(parts, fmt.Sprintf("U+%04X", r))
	}
	shown := g
	switch g {
	case "\n":
		shown = "\\n"
	case "\r\n":
		shown = "\\r\\n"
	case "\t":
		shown = "\\t"
	case " ":
		shown = "space"
	}
	msg := fmt.Sprintf("%q (%s)", shown, strings.Join(parts, " "))
	if r, _ := utf8.DecodeRuneInString(g); utf8.RuneCountInString(g) == 1 {
		msg += fmt.Sprintf(" Dec %d Hex %x", r, r)
	}
	var bytes []string
	for i := 0; i < len(g); i++ {
		bytes = append(bytes, fmt.Sprintf("0x%02x", g[i]))
	}
	m.message = msg + " UTF-8 " + strings.Join(bytes, " ")
}
