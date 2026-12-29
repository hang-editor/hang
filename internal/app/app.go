// Package app is hang's Bubble Tea program. It owns the editor and turns
// terminal messages into key presses, and the editor's effects into I/O.
package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v2"

	"code.knabel.dev/zirric-lang/hang/internal/config"
	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/syntax"
)

// Model is the whole program state. Only Update changes it.
type Model struct {
	ed    *editor.Editor
	path  string
	saved int // the editor revision last written to path

	width, height int
	top, left     int // first visible line and column

	// prompt is the command line while it is open.
	prompt *prompt
	// message is shown in the bottom row until the next key.
	message string
	isError bool

	quitting bool

	opts Options
	host *config.Host
	// busy names the plugin whose answer is still awaited, or "".
	busy string
	// configErr is the full error of the last config load, for
	// :config-error.
	configErr error

	// Highlighting: hl moves with every edit; lexed is the version last
	// lexed, and lexing is true while a lexer runs.
	lexer  chroma.Lexer
	hl     syntax.Highlights
	lexed  int
	lexing bool
}

// Options configure the program.
type Options struct {
	// ConfigDir is the Zirric config folder, or "" to run without a config.
	ConfigDir string
	// Config passes options to the config loader, for tests.
	Config config.Options
	// PluginWait is how long a key press waits for a plugin before going on
	// without it; the default is 50 ms.
	PluginWait time.Duration
}

type prompt struct {
	label  string
	text   string
	submit func(input string) tea.Cmd
}

// Open loads path into a new model. A missing file opens empty and is
// created on the first save.
func Open(path string, opts Options) (*Model, error) {
	contents, exists, err := readFile(path)
	if err != nil {
		return nil, err
	}
	m := New(path, contents, opts)
	if !exists && m.message == "" {
		m.message = "[new file]"
	}
	return m, nil
}

// New returns a model editing contents, to be saved to path.
func New(path, contents string, opts Options) *Model {
	if opts.PluginWait == 0 {
		opts.PluginWait = 50 * time.Millisecond
	}
	ed := editor.NewHelix(contents)
	m := &Model{ed: ed, path: path, saved: ed.Revision(), width: 80, height: 24, opts: opts,
		lexer: syntax.Lexer(path, contents), hl: syntax.Highlights{Version: ed.Version()}, lexed: -1}
	m.loadConfig()
	return m
}

// Editor returns the editor, for tests.
func (m *Model) Editor() *editor.Editor { return m.ed }

func (m *Model) Init() tea.Cmd { return m.syncHighlights() }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	return m, tea.Batch(cmd, m.syncHighlights())
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m.key(msg.String())
	case pluginDone:
		return m.pluginDone(msg)
	case lexed:
		m.lexedResult(msg)
	case tea.PasteMsg:
		if m.prompt != nil {
			m.prompt.text += strings.ReplaceAll(msg.Content, "\n", " ")
		} else if m.ed.Mode().Insert {
			m.ed.InsertText(msg.Content)
		}
	}
	m.scroll()
	return nil
}

// key handles one key press, written as hang writes keys.
func (m *Model) key(k string) tea.Cmd {
	m.message, m.isError = "", false
	if m.prompt != nil {
		return m.promptKey(k)
	}
	m.ed.HandleKey(k)
	m.editorMessage()
	cmd := m.effects()
	m.scroll()
	return cmd
}

// effects performs what the editor asked for.
func (m *Model) effects() tea.Cmd {
	var cmds []tea.Cmd
	for _, eff := range m.ed.TakeEffects() {
		switch eff := eff.(type) {
		case editor.OpenCommandLine:
			m.prompt = &prompt{label: ":", submit: m.runCommand}
		case editor.OpenPrompt:
			m.prompt = &prompt{label: eff.Label + " ", submit: func(input string) tea.Cmd {
				eff.Submit(m.ed, input)
				if !m.ed.Mode().Insert {
					m.ed.Commit()
				}
				m.editorMessage()
				return m.effects()
			}}
		case editor.CallPlugin:
			cmds = append(cmds, m.callPlugin(eff))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) promptKey(k string) tea.Cmd {
	switch k {
	case "esc", "ctrl+c":
		m.prompt = nil
	case "enter":
		p := m.prompt
		m.prompt = nil
		cmd := p.submit(p.text)
		m.scroll()
		return cmd
	case "backspace":
		if m.prompt.text == "" {
			m.prompt = nil
		} else {
			r := []rune(m.prompt.text)
			m.prompt.text = string(r[:len(r)-1])
		}
	case "space":
		m.prompt.text += " "
	default:
		if len([]rune(k)) == 1 {
			m.prompt.text += k
		}
	}
	return nil
}

// editorMessage shows the editor's latest message, if it has one.
func (m *Model) editorMessage() {
	if m.ed.Message != "" {
		m.message, m.isError = m.ed.Message, m.ed.IsError
	}
}

// runCommand runs a typed command line, such as "w" or "q!".
func (m *Model) runCommand(line string) tea.Cmd {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return nil
	}
	name, args := fields[0], fields[1:]
	switch name {
	case "w", "write":
		m.write(args)
	case "q", "quit":
		if m.ed.Modified(m.saved) {
			m.fail("unsaved changes, use :q! to discard them")
			return nil
		}
		return m.quit()
	case "q!", "quit!":
		return m.quit()
	case "config-reload":
		m.loadConfig()
		if !m.isError {
			m.message = "config reloaded"
		}
	case "config-error":
		if m.configErr == nil {
			m.message = "the config loaded without errors"
		} else {
			m.fail(oneLine(m.configErr.Error()))
		}
	case "wq", "x", "write-quit":
		if m.write(args) {
			return m.quit()
		}
	default:
		m.fail(fmt.Sprintf("no command %q", name))
	}
	return nil
}

func (m *Model) write(args []string) bool {
	if len(args) > 0 {
		m.path = args[0]
	}
	if m.path == "" {
		m.fail("no file name, use :w <path>")
		return false
	}
	m.ed.Commit()
	if err := writeFile(m.path, m.ed.Text().String()); err != nil {
		m.fail(err.Error())
		return false
	}
	m.saved = m.ed.Revision()
	m.message = fmt.Sprintf("%q written, %dL %dB", filepath.Base(m.path), m.ed.Text().LenLines(), m.ed.Text().Len())
	return true
}

func (m *Model) fail(msg string) { m.message, m.isError = msg, true }

func (m *Model) quit() tea.Cmd {
	m.quitting = true
	return tea.Quit
}

// textHeight is the number of rows for the document.
func (m *Model) textHeight() int { return max(m.height-2, 1) }

// scroll keeps the primary cursor on screen.
func (m *Model) scroll() {
	t := m.ed.Text()
	pos := m.ed.Selection().PrimaryRange().Cursor(t)
	line := t.ByteToLine(pos)
	const margin = 3
	h := m.textHeight()
	mg := min(margin, (h-1)/2)
	if line < m.top+mg {
		m.top = max(line-mg, 0)
	}
	if line >= m.top+h-mg {
		m.top = line - h + mg + 1
	}
	m.top = max(0, min(m.top, t.LenLines()-1))

	col := editor.VisualColumn(t, pos)
	w := max(m.width-m.gutterWidth(), 1)
	if col < m.left {
		m.left = col
	}
	if col >= m.left+w {
		m.left = col - w + 1
	}
}
