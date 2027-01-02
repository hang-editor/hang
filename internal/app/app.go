// Package app is hang's Bubble Tea program. It owns the editor and turns
// terminal messages into key presses, and the editor's effects into I/O.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v2"

	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/editorconfig"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/recovery"
	"github.com/hang-editor/hang/internal/shell"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/ui/picker"
	"typefox.dev/lsp"
)

// Model is the whole program state. Only Update changes it.
type Model struct {
	// replaying counts the macro keys being replayed (replayKey), and
	// replayed holds their commands until the key that replays is done.
	replaying int
	replayed  []tea.Cmd
	// replayErr is the first error a replayed key gave, shown when the
	// macro ends, as later keys clear the message.
	replayErr string
	hierarchyState
	job *runJob // the shell command :run started last
	// shells are the shell commands running in the background for
	// buffers' selections and :sh.
	shells []*shellRunning
	// agent is the coding agent :agent started, if it runs; agentName
	// is the one :agent starts, "" for the first one installed.
	agent     *agentState
	agentName string
	// commandRuns are the server commands that have not finished, by
	// the progress tokens of their work; commandSeq numbers the tokens.
	commandRuns map[string]*commandRun
	commandSeq  int
	// lateRuns are commands that finished without a result, which
	// take what their server says next as one, for commandLate.
	lateRuns []*commandRun
	// agents are those :agent can start: the built-in ones, as the config
	// changed them.
	agents []agent.Config
	output *buffer // the buffer :run writes to

	// bufs are the open files, in the order they were opened; b is the one
	// shown. They share registers and macros.
	bufs   []*buffer
	b      *buffer
	shared *editor.Shared
	modes  []*editor.Mode

	// The windows: root is the layout, win the focused window, which
	// shows b.
	root    *node
	win     *window
	nextWin int

	// Language servers by name and root, and their events.
	servers   map[string]*server
	lspEvents chan any
	listening bool

	// recovering is true while copies of unsaved buffers are written.
	recovering bool

	// hover is documentation shown by the cursor until the next key.
	hover string

	// comp is the open completion menu, or nil; compSeq numbers requests
	// so that only the latest answer opens it.
	comp    *completion
	compSeq int

	// symbolSeq numbers symbol requests; symbolClient and symbolQuery are
	// the server and query of the open workspace symbol picker.
	symbolSeq    int
	symbolClient *hlsp.Client
	symbolQuery  string
	// serverConfigs are the language servers in use: the built-in ones as
	// the config changed them.
	serverConfigs []hlsp.ServerConfig
	// snip is the snippet whose tabstops tab visits.
	snip *snippet
	// startPicker opens the file picker at start, for a directory given
	// to Open.
	startPicker bool
	// filesRoot, when set, is the folder the next file picker lists;
	// pickedRoot is the one the open file picker lists.
	filesRoot, pickedRoot string
	// previews are the files read for the previews of previewsOf.
	previews   previewCache
	previewsOf *picker.Picker
	// previewLexing is set while a preview is highlighted.
	previewLexing bool
	// listing is the folder path completion read last.
	listing *dirListing
	// asks are the servers' questions waiting for an answer, the shown one
	// first.
	asks []question
	// compCmd is work a completion menu key started, such as resolving
	// the item it inserted.
	compCmd tea.Cmd
	// inlayHints shows the language servers' inlay hints; :inlay-hints
	// turns them on and off.
	inlayHints bool
	// softWrap wraps long lines at the window's width (soft-wrap.enable).
	softWrap bool
	// lineNumber is "absolute" or "relative" (the line-number option).
	lineNumber string
	// cursorLine highlights the lines with a cursor (the cursorline option).
	cursorLine bool
	// indentGuides draws indent guides (the indent-guides.render option).
	indentGuides bool
	// whitespace is "none" or "all" (the whitespace.render option).
	whitespace string
	// bufferline is "never", "always" or "multiple" (the bufferline option).
	bufferline string
	// statusLeft, statusCenter and statusRight are the status line\'s
	// elements (the statusline options).
	statusLeft, statusCenter, statusRight []string
	// debug is the running debug session, or nil.
	debug *debugSession
	// debugStarting is a debug session that is still starting.
	debugStarting *startingDebug
	// lastDebug is what :debug-restart starts again.
	lastDebug *lastDebug
	// configDebuggers are the debuggers the config adds.
	configDebuggers []Debugger
	// mcp is the server agents reach hang through, when listening;
	// mcpFailed stops trying after listening failed.
	mcp       *mcpServer
	mcpFailed bool
	// debugTests are the config's test launch arguments, by debugger.
	debugTests map[string]map[string]any
	// clientCommands are the server commands the config carries out, by
	// name (hang.ClientCommand), before the built-in ones.
	clientCommands map[string]*config.ClientCommand
	// pluginCommands are the commands the config adds, by name
	// (hang.Commands).
	pluginCommands map[string]*config.PluginCommand
	// exceptionChoice are the exception filters :debug-exceptions chose,
	// nil for the debugger\'s defaults.
	exceptionChoice *[]string
	// debugEnding are the sessions being ended in the background.
	debugEnding sync.WaitGroup
	// watches are the expressions evaluated at every stop.
	watches []string
	// cursorBlink lets the terminal blink the cursor (cursor-blink).
	cursorBlink bool
	// mouseOn takes clicks, drags and the wheel (mouse), drag the
	// selection being made.
	mouseOn bool
	// mcpOn lets agents reach hang through its socket (mcp).
	mcpOn bool
	// inlineBlame draws who last changed the cursor line after it.
	inlineBlame bool
	// inlineValues shows the stopped frame's variables' values on the
	// lines above the stop (debug.inline-values).
	inlineValues bool
	// hooks are the config's hang.On functions by event; events wait for
	// them, and inHook is set while they run.
	hooks map[string][]*config.Plugin
	// pluginCtx is cancelled to stop what plugins run in the background.
	pluginCtx context.Context
	// positions are the cursor positions of files (positions.go).
	positions        map[string]position
	positionsChanged bool
	// layouts caches the layouts of lines (see keepLayout).
	layouts map[layoutKey]editor.Layout
	// lastLayouts are each line's last layouts, for laying a line out
	// again from where an edit changed it.
	lastLayouts map[lastKey]lastLayout
	pluginStop  context.CancelFunc
	events      []hookEvent
	inHook      bool
	// messages are the status line's messages so far, for :log-open;
	// logged is the last one recorded, so a message stays one entry.
	messages []string
	logged   string
	// keyTimeout is how many milliseconds insert mode waits for the
	// rest of a sequence of typed keys (the key-timeout option); keySeq
	// counts keys, so a wait knows whether one came.
	keyTimeout, keySeq int
	// rulers are the columns the rulers option marks, counted from 1.
	rulers []int
	// commitPending is a commit message buffer just written.
	commitPending *buffer
	// tree is the file tree beside the windows, nil when hidden.
	tree *fileTree
	drag *drag
	// scrolloff and textWidth are the options of those names.
	scrolloff, textWidth int
	// farDiags are diagnostics for files no buffer shows, by URI.
	farDiags map[string]farDiagnostics
	// wsResults are the result ids of each server's workspace diagnostic
	// reports, by URI.
	wsResults map[*hlsp.Client]map[string]string

	// sig is the signature help shown in insert mode, or nil.
	sig    *signature
	sigSeq int

	// picker is open over the text, or nil.
	picker     *picker.Picker
	pickerKind string
	// lastPicker is the picker closed last, which space ' reopens.
	lastPicker lastPicker
	// exitCode is what :cquit asks the program to exit with.
	exitCode int
	// theme names the built-in theme in use.
	theme string
	// searchQuery and searchSeq are the global search's last pattern and
	// request; older answers are dropped.
	searchQuery string
	searchSeq   int

	width, height int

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
	// linked are the ranges typed into together, during insert mode.
	linked *linked
	// saveNote is a problem met while preparing a write, shown with its
	// result.
	saveNote string
}

// buffer is one open file, with what the view remembers of it.
// hierClient and hierName are the server and command of the open
// hierarchy tree, to ask about entries as they are opened.
type hierarchyState struct {
	hierClient *hlsp.Client
	hierName   string
}

type buffer struct {
	// colMarks are where visual columns are counted from next time
	// (visualColumn), sorted, for the text of version.
	colMarks struct {
		version, tab int
		ok           bool
		marks        []editor.ColumnMark
	}
	// panel marks a plugin's hang.Panel buffer, found by its title.
	panel bool
	// panelRuns are a hang.StyledPanel's lines' functions, which enter
	// runs in the window panelFrom (the one focused when it was shown).
	panelRuns []*config.Plugin
	panelFrom *window
	// leftAt is when a window last stopped showing the buffer, for the
	// recent file picker.
	leftAt time.Time
	// announced is set once the open hooks have been told of the file.
	announced bool
	// encoding is how the file holds the text (encUTF8 and the others),
	// "" for UTF-8 too.
	encoding string
	// baseStale says the index changed while the gutter's base loaded.
	baseStale bool
	// term is the terminal a :terminal buffer shows.
	term *terminal
	// commitIn is the repository a commit message buffer commits in.
	commitIn string
	ed       *editor.Editor
	path     string
	// blame is git blame for blameVersion, by line; blaming while git
	// runs, blameOff when the file is not in git.
	blame             []blameLine
	blameVersion      int
	blaming, blameOff bool
	// title names a buffer hang writes, such as the servers' log.
	title string
	// uri names a document a language server provides
	// (workspace/textDocumentContent); such a buffer has no path.
	uri string
	// run is the command whose output the buffer shows (:run).
	run   string
	saved int // the editor revision last written to path
	// stamp is what the file looked like when last read or written.
	stamp stamp
	// changedElsewhere is set when the file changed on disk while the
	// buffer had changes of its own; a write or :reload clears it.
	changedElsewhere bool

	// Highlighting: hl moves with every edit; lexed is the version last
	// lexed, and lexing is true while a lexer runs.
	lexer chroma.Lexer
	hl    syntax.Highlights
	lexed int
	// reveal asks for the window to scroll to a restored cursor.
	reveal bool
	// lexFrom and lexTo are the part of a large text lexed at version lexed.
	lexFrom, lexTo int
	lexing         bool
	// sem are the language server's classes, drawn over hl; semAsked is
	// the version last asked for, semBusy is true while a request runs.
	sem      syntax.Highlights
	semAsked int
	semBusy  bool
	// semRange is the version and lines last asked for with
	// semanticTokens/range (the visible ones), semRangeBusy is true while
	// that request runs.
	semRange     [3]int
	semRangeBusy bool
	// semFull is the version the last whole-document answer was for.
	semFull int
	// hints are the server's inlay hints; hintsAsked and hintsBusy work
	// like semAsked and semBusy.
	hints      hints
	hintsAsked int
	hintsBusy  bool

	// swatches show the colors the server found; colorsAsked is the
	// version last asked for.
	swatches    hints
	colorsAsked int
	colorsBusy  bool

	// foldsAsked is the version last asked for folding ranges.
	foldsAsked int
	foldsBusy  bool

	// lenses are the code lenses; lensAsked is the version last asked for.
	lenses    lenses
	lensAsked int
	lensBusy  bool
	// outlineAsked and outlineBusy track document symbol requests, like
	// semAsked and semBusy.
	outlineAsked int
	outlineBusy  bool

	// Recovery: recovered is the version last copied, onDisk whether a
	// copy exists, and offer a copy left by an earlier session.
	recovered  int
	onDisk     bool
	offer      *recovery.Entry
	damaged    bool // the copy left for the file cannot be read back
	recoverErr error

	// docs are the buffer as its language servers know it; lspChecked
	// says whether servers were looked for.
	docs       []*document
	lspChecked bool
	// force lets the next write replace a read-only file (:w! and the like).
	force bool

	// config holds the .editorconfig properties of the file.
	config editorconfig.Properties
	// charset is the encoding :reopen-encoding read the file in, which
	// :reload keeps, over the .editorconfig's.
	charset string
	// cr says the file breaks lines with lone carriage returns, held as
	// line feeds in the buffer and written back as they were.
	cr bool

	// Changes against git: base is the file's text in HEAD, or nil.
	baseState int
	base      *string
	// branch is the git branch where the file is (version-control).
	branch  string
	diffed  int
	diffing bool
}

// Options configure the program.
type Options struct {
	// ConfigDir is the Zirric config folder, or "" to run without a config.
	ConfigDir string
	// InitConfig creates the starter config in a folder, for :config-open
	// when there is none; the default is config.Init.
	InitConfig func(dir string) error
	// Config passes options to the config loader, for tests.
	Config config.Options
	// Clipboard is the system clipboard; the default finds one.
	Clipboard editor.Clipboard
	// Shell runs the shell commands (| ! $); the default is sh -c.
	Shell editor.ShellFunc
	// Servers are the language servers to start for matching files.
	Servers []hlsp.ServerConfig
	// OpenExternal opens a web page a language server asks to show; nil
	// uses the system's opener.
	OpenExternal func(uri string) error
	// RecoveryDir is where copies of unsaved buffers go; "" keeps none.
	RecoveryDir string
	// Piped is text piped into hang, shown first in a buffer without a
	// file; "" for none.
	Piped string
	// StateDir is where hang remembers where the cursor was in each file;
	// "" remembers nothing.
	StateDir string
	// Debuggers are the debug adapters :debug-start can use.
	Debuggers []Debugger
	// Restore reopens the files open when hang last quit in the working
	// directory (hang --restore).
	Restore bool
	// Root is the folder the file picker lists; "" is the working
	// directory.
	Root string
	// PluginWait is how long a key press waits for a plugin before going on
	// without it; the default is 50 ms.
	PluginWait time.Duration
	// DiskPoll is how often open files are checked for changes made
	// elsewhere; zero never checks.
	DiskPoll time.Duration
	// Agents are the coding agents :agent can start, used when installed.
	Agents []agent.Config
	// Overrides change what the config sets, from the environment and
	// the command line.
	Overrides Overrides
	// MCPSocket is the Unix socket hang listens on for agents (`hang
	// mcp` connects to it); empty listens on none.
	MCPSocket string
	// Self is the command that runs this hang, as os.Executable gives
	// it: hang gives the agents it starts `Self mcp` as an MCP server,
	// to read it. Empty offers them none.
	Self string
}

// Open loads files into a new model, showing the first. A missing file
// opens empty and is created on the first save.
func Open(paths []string, opts Options) (*Model, error) {
	m := newModel(opts)
	var failed []string // why files could not be opened: the others are
	for _, p := range paths {
		// A directory opens the file picker on it; the first one counts.
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			if !m.startPicker {
				m.opts.Root, m.startPicker = p, true
			}
			continue
		}
		// file:line and file:line:column, when no file has that name.
		if g := lineSuffix.FindStringSubmatch(p); g != nil && !fileExists(p) && fileExists(g[1]) {
			b, err := m.openFile(g[1])
			if err != nil {
				failed = append(failed, err.Error())
				continue
			}
			line, _ := strconv.Atoi(g[2])
			col, _ := strconv.Atoi(g[3])
			goToLine(b, line, col)
			continue
		}
		if _, err := m.openFile(p); err != nil {
			failed = append(failed, err.Error())
		}
	}
	first := (*buffer)(nil)
	if opts.Piped != "" {
		first = m.addBuffer("", opts.Piped)
	}
	if len(m.bufs) == 0 {
		m.addBuffer("", "")
	}
	if first == nil {
		first = m.bufs[0]
	}
	m.setWindow(first)
	if len(failed) > 0 {
		m.fail(strings.Join(failed, "; "))
	}
	if opts.Restore {
		if err := m.restoreSession(); err != nil {
			m.fail(err.Error())
		}
	}
	return m, nil
}

// New returns a model editing contents, to be saved to path.
func New(path, contents string, opts Options) *Model {
	m := newModel(opts)
	m.setWindow(m.addBuffer(path, contents))
	return m
}

func newModel(opts Options) *Model {
	if opts.PluginWait == 0 {
		opts.PluginWait = 50 * time.Millisecond
	}
	shared := editor.NewSharedState()
	shared.Clipboard = opts.Clipboard
	shared.AutoPairs = true // as in Helix
	shared.Shell = opts.Shell
	if shared.Shell == nil {
		shared.Shell = shell.Runner(shell.Default)
	}
	shared.ShellInBackground = true
	if shared.Clipboard == nil {
		shared.Clipboard = systemClipboard()
	}
	m := &Model{shared: shared, width: 80, height: 24, opts: opts, inlayHints: true, lineNumber: "absolute", whitespace: "none", bufferline: "never",
		statusLeft: defaultStatusLeft, statusCenter: defaultStatusCenter, statusRight: defaultStatusRight,
		scrolloff: 3, textWidth: editor.DefaultTextWidth, keyTimeout: 1000, mouseOn: true, mcpOn: true, softWrap: true, inlineValues: true,
		servers: map[string]*server{}, lspEvents: make(chan any, 1024)}
	shared.Complete = m.completeCommandLine
	shared.ReplayKey = m.replayKey
	m.setTheme(DefaultTheme)
	m.loadConfig()
	return m
}

// addBuffer adds a buffer for contents, to be saved to path.
func (m *Model) addBuffer(path, contents string) *buffer {
	ed := editor.NewShared(contents, m.modes, "normal", m.shared)
	ed.Path = path
	b := &buffer{ed: ed, path: path, saved: ed.Revision(), recovered: -1, config: m.editorConfig(path),
		lexer: syntax.Lexer(path, contents), hl: syntax.Highlights{Version: ed.Version()}, lexed: -1,
		sem: syntax.Highlights{Version: ed.Version()}, semAsked: -1, semRange: [3]int{-1}, semFull: -1, hints: hints{version: ed.Version()}, hintsAsked: -1, outlineAsked: -1,
		lenses: lenses{version: ed.Version()}, lensAsked: -1, foldsAsked: -1, swatches: hints{version: ed.Version()}, colorsAsked: -1}
	configure(b)
	b.stamp = stampOf(path)
	m.bufs = append(m.bufs, b)
	return b
}

// openFile returns the buffer of path, reading the file if it is not open
// yet. A missing file opens empty.
func (m *Model) openFile(path string) (*buffer, error) {
	abs, _ := filepath.Abs(path)
	for _, b := range m.bufs {
		if other, _ := filepath.Abs(b.path); b.path != "" && other == abs {
			return b, nil
		}
	}
	ec := m.editorConfig(path)
	contents, enc, exists, err := readFile(path, ec["charset"])
	if err != nil {
		return nil, err
	}
	contents, cr := fromCR(contents, ec["end_of_line"])
	b := m.addBuffer(path, contents)
	b.encoding, b.cr = enc, cr
	if !exists {
		m.message = "[new file]"
	}
	m.checkRecovery(b)
	m.restorePosition(b)
	return b, nil
}

// setWindow starts with one window showing b.
func (m *Model) setWindow(b *buffer) {
	w := m.newWindow(b)
	m.root = &node{win: w}
	m.focus(w)
}

// show makes b the buffer of the focused window.
func (m *Model) show(b *buffer) {
	old := m.win.b
	if b != old {
		old.ed.PushJump() // switching buffers is a jump, as in Helix
	}
	m.showOnly(b)
	if b != old {
		m.dropScratch(old)
	}
}

// dropScratch closes a buffer that a file replaced when it is an empty,
// unchanged scratch buffer no window shows, as Helix does.
func (m *Model) dropScratch(b *buffer) {
	if b.path != "" || b.term != nil || b.ed.Text().Len() > 0 || b.ed.Modified(b.saved) || b.ed.Busy() != "" {
		return
	}
	for _, w := range m.windows() {
		if w.b == b {
			return
		}
	}
	if i := m.bufferIndex(b); i >= 0 {
		m.bufs = append(m.bufs[:i:i], m.bufs[i+1:]...)
	}
}

// showOnly shows b in the focused window without recording a jump. The
// window keeps where each buffer it showed was scrolled to, as Helix
// keeps a view's offset per document.
func (m *Model) showOnly(b *buffer) {
	if w := m.win; b != w.b {
		// As Helix's docs_access_history: each buffer once, the last left last.
		w.accessed = append(slices.DeleteFunc(w.accessed, func(o *buffer) bool { return o == w.b }), w.b)
		w.b.leftAt = time.Now()
		if w.scrolls == nil {
			w.scrolls = map[*buffer][2]int{}
		}
		w.scrolls[w.b] = [2]int{w.top, w.left}
		s := w.scrolls[b]
		w.top, w.left = min(s[0], max(b.ed.Text().LenLines()-1, 0)), s[1]
		w.topRow = 0
	}
	m.win.b = b
	m.focus(m.win)
}

// Editor returns the editor, for tests.
func (m *Model) Editor() *editor.Editor { return m.b.ed }

func (m *Model) Init() tea.Cmd {
	var pick tea.Cmd
	if m.startPicker {
		m.startPicker = false
		pick = m.openPicker("files")
	}
	return tea.Batch(m.syncHighlights(), m.syncDiff(), m.tickRecovery(), m.tickDisk(), m.attachServers(), m.syncMCP(), pick)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	m.revealCursor()
	cmd = tea.Batch(cmd, m.commitWritten(), m.syncHooks(), m.syncMCP())
	m.logMessage()
	m.syncTree()
	m.syncDocuments()
	m.syncFocus()
	return m, tea.Batch(cmd, m.syncHighlights(), m.syncSemantic(), m.syncHints(), m.syncOutline(), m.syncLenses(), m.syncFolds(), m.syncColors(), m.syncPull(), m.syncDiff(), m.syncBlame(), m.attachServers(), m.syncBreakpoints(), m.syncTreeGit(), m.syncDiffPreview(), m.syncPreviewLex())
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if t := m.b.term; t != nil && t.typing && m.picker == nil {
			return m.terminalKey(msg)
		}
		return m.key(msg.String())
	case tea.MouseMsg:
		return m.mouse(msg)
	case pluginDone:
		return m.pluginDone(msg)
	case answered:
		return m.answeredPlugin(msg)
	case treeGit:
		m.treeGitRead(msg)
	case diffRead:
		m.diffReadDone(msg)
	case previewLexed:
		m.previewLexedDone(msg)
	case keyTimedOut:
		if msg.seq == m.keySeq && msg.b == m.b { // no key since
			m.b.ed.FlushPending()
			m.scroll()
		}
	case lexed:
		m.lexedResult(msg)
		if msg.b != m.b {
			// A buffer not shown in the focused window, such as the
			// agent's pane, may have changed while it was lexed.
			return m.syncHighlightsOf(msg.b)
		}
	case filesListed:
		m.filesListed(msg)
	case lspStarted:
		return m.lspStarted(msg)
	case lspEvent:
		return m.lspEvent(msg)
	case lspLocations:
		return m.lspLocations(msg)
	case lspHover:
		m.lspHover(msg)
	case lspCompleted:
		m.lspCompleted(msg)
	case lspWillMove:
		m.lspWillMove(msg)
	case lspColors:
		m.lspColors(msg)
	case lspOnType:
		m.lspOnType(msg)
	case lspLinked:
		m.lspLinked(msg)
	case lspHierarchy:
		m.lspHierarchy(msg)
	case lspMonikers:
		m.lspMonikers(msg)
	case lspFolds:
		m.lspFolds(msg)
	case lspLenses:
		m.lspLenses(msg)
	case searchResults:
		m.searchResults(msg)
	case changedList:
		m.changedList(msg)
	case lspFileTargets:
		return m.openTargets(msg.b, msg.targets, msg.split)
	case lspWillFiles:
		return m.lspWillFiles(msg)
	case lspWorkspaceDiags:
		m.lspWorkspaceDiags(msg)
	case lspPulled:
		m.lspPulled(msg)
	case lspSaveEdits:
		return m.lspSaveEdits(msg)
	case lspOutline:
		m.lspOutline(msg)
	case debugThreads:
		m.debugThreadsShown(msg)
	case debugThreadChosen:
		return m.debugThreadChosenShown(msg)
	case debugEvaluated:
		m.debugEvaluatedShown(msg)
	case debugFrames:
		m.debugFramesShown(msg)
	case debugVariables:
		m.debugVariablesShown(msg)
	case lspExpanded:
		m.lspExpanded(msg)
	case lspHighlights:
		m.lspHighlights(msg)
	case lspItem:
		m.lspItem(msg)
	case lspTokens:
		m.lspTokens(msg)
	case lspHints:
		m.lspHints(msg)
	case lspPresentations:
		m.lspPresentations(msg)
	case lspResolvedSymbol:
		return m.lspResolvedSymbol(msg)
	case replaceFound:
		m.replaceFound(msg)
	case lspContent:
		m.lspContent(msg)
	case terminalOutput:
		return m.terminalOutput(msg)
	case committed:
		m.committedResult(msg)
		return nil
	case staged:
		m.stagedResult(msg)
		return nil
	case blamed:
		m.blamedResult(msg)
	case copilotSignIn:
		return m.copilotSignedIn(msg)
	case copilotDone:
		m.copilotDone(msg)
	case lspRunnables:
		m.lspRunnables(msg)
	case runOutput:
		return m.runOutput(msg)
	case shellDone:
		m.shellEnded(msg)
	case agentStarted:
		return m.agentStartedMsg(msg)
	case agentEventMsg, agentRead, agentWrite, agentPermission, agentForm, agentQuestion:
		return m.agentMsg(msg)
	case agentSettingSet:
		m.agentSettingSetMsg(msg)
	case agentPastListed:
		m.agentPastListedMsg(msg)
	case agentModeSet:
		m.agentModeSetMsg(msg)
	case agentTick:
		return m.agentTickMsg(msg)
	case agentSignInChosen:
		return m.agentSignInMsg(msg)
	case agentAnswered:
		if msg.st == m.agent {
			m.agentAnsweredMsg(msg)
			return msg.st.listen()
		}
	case agentFormAnswered:
		if msg.st == m.agent {
			m.agentAppend(msg.st, "\n→ "+msg.summary, "tool")
			return msg.st.listen()
		}
	case lspSymbols:
		m.lspSymbols(msg)
	case lspPrepared:
		m.lspPrepared(msg)
	case lspEdited:
		m.lspEdited(msg)
	case lspActions:
		m.lspActions(msg)
	case lspResolved:
		return m.lspResolved(msg)
	case workspaceDone:
		m.workspaceDone(msg)
	case lspExecuted:
		return m.commandExecuted(msg)
	case commandSettled:
		return m.commandSettledMsg(msg)
	case commandLateEnded:
		m.commandLateEndedMsg(msg)
	case lspSignature:
		m.lspSignature(msg)
	case lspFormatted:
		return m.lspFormatted(msg)
	case lspRestart:
		if msg.srv.client == nil && !m.quitting {
			return m.startServer(msg.srv)
		}
	case diskTick:
		return tea.Batch(m.checkDisk(), m.tickDisk())
	case diskChecked:
		m.diskChecked(msg)
	case recoveryTick:
		return tea.Batch(m.saveRecovery(), m.tickRecovery())
	case recoveryWritten:
		m.recoveryWritten(msg)
	case baseLoaded:
		m.baseLoaded(msg)
	case debugStarted:
		return m.debugStarted(msg)
	case debugChildAsked:
		return m.startChild(msg)
	case debugChildStarted:
		return m.debugChildShown(msg)
	case debugNotSetDue:
		m.notSetShown(msg)
	case pickChildren:
		m.pickChildrenShown(msg)
	case debugSlow:
		m.debugSlowShown(msg)
	case debugEvent:
		return m.debugEvent(msg)
	case debugStopped:
		return m.debugStopped(msg)
	case debugLocals:
		m.debugLocalsArrived(msg)
	case mcpCall:
		return m.mcpCalled(msg)
	case debugTerminalStarted:
		return m.debugTerminalShown(msg)
	case debugWatched:
		m.debugWatchedShown(msg)
	case debugBreakpointsSet:
		m.debugBreakpointsSetShown(msg)
	case debugDone:
		if msg.err != nil {
			m.fail("debug: " + oneLine(msg.err.Error()))
		}
	case diffed:
		m.diffedResult(msg)
	case tea.PasteMsg:
		if m.picker != nil {
			m.picker.SetQuery(m.picker.Query() + strings.ReplaceAll(msg.Content, "\n", " "))
		} else if _, _, open := m.b.ed.Prompt(); open {
			m.b.ed.PromptInsert(msg.Content)
		} else if m.b.term != nil && m.b.term.typing {
			m.b.term.emu.Paste(msg.Content)
		} else if m.b == m.output && m.b.ed.Mode().Insert {
			m.typeInput(msg.Content)
		} else if m.agent != nil && m.b == m.agent.b && m.b.ed.Mode().Insert {
			m.agentType(m.agent, m.agent.typed+strings.ReplaceAll(msg.Content, "\n", " "))
		} else if m.b.ed.Mode().Insert {
			m.b.ed.InsertText(m.b.ed.WithLineEnding(msg.Content))
			if m.comp != nil {
				m.refilter()
			}
		}
	}
	m.scroll()
	return nil
}

// key handles one key press, written as hang writes keys.
func (m *Model) key(k string) tea.Cmd {
	cmd := m.handleKey(k)
	if m.replaying == 0 && len(m.replayed) > 0 {
		cmd = tea.Batch(append(m.replayed, cmd)...)
		m.replayed = nil
	}
	if m.replaying == 0 && m.replayErr != "" {
		if !m.isError { // the macro's first error, unless one came last
			m.message, m.isError = m.replayErr, true
		}
		m.replayErr = ""
	}
	return cmd
}

// replayKey handles a key of a macro as if pressed, with its effects,
// so the next key of the macro sees them.
func (m *Model) replayKey(k string) {
	m.replaying++
	defer func() { m.replaying-- }()
	m.replayed = append(m.replayed, m.handleKey(k))
	if m.isError && m.replayErr == "" {
		m.replayErr = m.message
	}
}

func (m *Model) handleKey(k string) tea.Cmd {
	m.message, m.isError = "", false
	m.hover = ""
	if m.picker != nil {
		return m.pickerKey(k)
	}
	if m.tree != nil && m.tree.focused {
		return m.treeKey(k)
	}
	if k == "enter" && len(m.b.panelRuns) > 0 && !m.b.ed.Mode().Insert && len(m.b.ed.PendingKeys()) == 0 {
		if _, _, open := m.b.ed.Prompt(); !open {
			return m.choosePanelLine()
		}
	}
	if t := m.b.term; t != nil {
		if _, _, open := m.b.ed.Prompt(); !open {
			if !t.done && (k == "i" || k == "a" || k == "enter") {
				t.typing = true
				t.emu.SetScrollOffset(0)
				return nil
			}
			// esc types again, sending esc: so esc esc sends esc from
			// typing, while esc and a key gives that key to hang.
			if !t.done && k == "esc" && len(m.b.ed.PendingKeys()) == 0 {
				t.sendEsc()
				return nil
			}
			if len(m.b.ed.PendingKeys()) == 0 && m.terminalViewKey(k) {
				return nil
			}
		}
	}
	if m.comp != nil && m.comp.b == m.b && m.b.ed.Mode().Insert && m.completionKey(k) {
		m.mirror()
		m.scroll()
		cmd := m.compCmd
		m.compCmd = nil
		return tea.Batch(cmd, m.resolveSelected())
	}
	if m.snip != nil && m.snippetKey(k) {
		m.scroll()
		return nil
	}
	if m.b == m.output && m.b.ed.Mode().Insert && m.inputKey(k) {
		m.scroll()
		return nil
	}
	if _, _, prompt := m.b.ed.Prompt(); k == "esc" && !prompt && m.b.ed.Mode().Name == "normal" && len(m.b.ed.PendingKeys()) == 0 && m.stopShell() {
		return nil
	}
	if m.agent != nil && m.b == m.agent.b && m.b.ed.Mode().Insert && m.agentInputKey(k) {
		m.scroll()
		return nil
	}
	before, wasInsert := m.b.ed.Version(), m.b.ed.Mode().Insert
	edited, win := m.b, m.win
	m.b.ed.SetViewport(win.top, win.top+m.textHeight()-1)
	m.b.ed.SetSoftWrap(m.wrapWidth(win))
	m.b.ed.SetLayoutSource(m.editorLayouts(m.b.ed))
	m.b.ed.SetColumns(bufferColumns{m.b})
	m.b.ed.HandleKey(k)
	if edited.ed.Version() != before && win.modified[0] != edited {
		win.modified = [2]*buffer{edited, win.modified[0]}
	}
	m.editorMessage()
	cmd := tea.Batch(m.effects(), m.compCmd) // compCmd: a commit character accepted an item
	m.compCmd = nil
	typed := k
	if k == "space" {
		typed = " "
	}
	cmd = tea.Batch(cmd, m.linkedAfterKey(wasInsert, before), m.formatOnType(k, before), m.afterInsertKey(k, before), m.signatureAfterKey(typed, m.b.ed.Version() != before))
	m.keySeq++
	if m.b.ed.TypingPending() && m.keyTimeout > 0 {
		seq, b := m.keySeq, m.b
		cmd = tea.Batch(cmd, tea.Tick(time.Duration(m.keyTimeout)*time.Millisecond, func(time.Time) tea.Msg { return keyTimedOut{seq, b} }))
	}
	m.scroll()
	return cmd
}

// keyTimedOut is the end of the wait for the next key of an insert mode
// sequence, as "j k".
type keyTimedOut struct {
	seq int
	b   *buffer
}

// effects performs what the editor asked for.
func (m *Model) effects() tea.Cmd {
	var cmds []tea.Cmd
	for _, eff := range m.b.ed.TakeEffects() {
		switch eff := eff.(type) {
		case editor.CommandLine:
			cmds = append(cmds, m.runCommand(eff.Line))
		case editor.RunCommand:
			cmds = append(cmds, m.runCommandWith(eff))
		case editor.CallPlugin:
			cmds = append(cmds, m.callPlugin(eff))
		case editor.CallBuiltin:
			cmds = append(cmds, m.callBuiltin(eff.Name, eff.Ctx, nil))
		case editor.SwitchBuffer:
			m.switchBuffer(eff.Delta)
		case editor.OpenFiles:
			cmds = append(cmds, m.gotoFiles(eff.Targets, eff.Split))
		case editor.WindowCommand:
			m.windowCommand(eff.Name, eff.Count)
		case editor.Suspend:
			cmds = append(cmds, tea.Suspend)
		case editor.Scroll:
			m.scrollView(eff.Name, eff.Count)
		case editor.ShellRun:
			cmds = append(cmds, m.startShell(m.b, eff))
		case editor.LSPRequest:
			switch eff.Name {
			case "completion":
				cmds = append(cmds, m.complete("", true))
			case "format-selections":
				cmds = append(cmds, m.formatCommand(true))
			case "rename":
				cmds = append(cmds, m.renameSymbol())
			case "code-action":
				cmds = append(cmds, m.codeActions())
			case "code-lens":
				cmds = append(cmds, m.runLens())
			case "expand-selection":
				cmds = append(cmds, m.expandSelection())
			default:
				cmds = append(cmds, m.lspRequest(eff.Name))
			}
		case editor.GotoJump:
			b, _ := eff.Jump.Doc.(*buffer)
			if b == nil || m.bufferIndex(b) < 0 {
				m.fail("that buffer is closed")
				continue
			}
			m.showOnly(b)
			b.ed.RestoreJump(eff.Jump)
		case renameTo:
			cmds = append(cmds, m.rename(eff))
		case editor.OpenPicker:
			cmds = append(cmds, m.openPicker(eff.Kind))
		}
	}
	return tea.Batch(cmds...)
}

// editorMessage shows the editor's latest message, if it has one.
func (m *Model) editorMessage() {
	if m.b.ed.Message != "" {
		m.message, m.isError = m.b.ed.Message, m.b.ed.IsError
	}
}

// runCommand runs a typed command line, such as "w" or "q!", read into
// the command's arguments (commandArgs).
func (m *Model) runCommand(line string) tea.Cmd {
	name, rest := cutName(line)
	if name == "" {
		return nil
	}
	return m.runArgs(name, m.commandArgs(name, rest))
}

// runArgs runs a command with its arguments, one per field the command
// declares in hang.commands, "" ones at the end left out: the form every
// way of running a command comes to, typed, bound to keys or run by the
// config.
func (m *Model) runArgs(name string, args []string) tea.Cmd {
	return m.runCommandWith(editor.RunCommand{Name: name, Args: args, Ctx: editor.Ctx{Count: 1}})
}

// askArgs asks, in the status line, for the first argument of c that
// hang asks for and that is neither given nor asked for already, the
// first one or one after an argument it asked for (so :replace regex
// with no text replaces with nothing); its answer runs c again. It
// reports whether it asked.
func (m *Model) askArgs(c editor.RunCommand) bool {
	labels := promptLabels[mainName(c.Name)]
	for i, label := range labels {
		if argAt(c.Args, i) != "" || c.Asked[i] || (i > 0 && !c.Asked[i-1]) {
			continue
		}
		m.b.ed.OpenPrompt(label, func(e *editor.Editor, answer string) {
			args := make([]string, max(len(c.Args), len(labels)))
			copy(args, c.Args)
			args[i] = answer
			asked := map[int]bool{i: true}
			for k := range c.Asked {
				asked[k] = true
			}
			e.Emit(editor.RunCommand{Name: c.Name, Args: args, Ctx: c.Ctx, Asked: asked})
		})
		return true
	}
	return false
}

// runCommandWith runs a command as runArgs does, with the count and
// register of the keys that ran it, first asking for the arguments hang
// asks for that are not given.
func (m *Model) runCommandWith(c editor.RunCommand) tea.Cmd {
	name, args := c.Name, c.Args
	if m.askArgs(c) {
		return nil
	}
	for len(args) > 0 && args[len(args)-1] == "" {
		args = args[:len(args)-1]
	}
	switch name {
	case "replace", "replace-all":
		return m.replaceCommand(name, argAt(args, 0), argAt(args, 1))
	case "w", "write":
		b := m.b
		return m.willCreate(m.newFiles(b, args), func() tea.Cmd {
			return m.beforeWrite([]*buffer{b}, func() tea.Cmd { m.on(b, func() { m.write(args) }); return nil })
		})
	case "format", "fmt":
		return m.formatCommand(false)
	case "q", "quit", "q!", "quit!":
		if m.closeWindow(m.win) {
			return nil // other windows remain, as in Helix
		}
		if name == "q" || name == "quit" {
			if !m.checkUnsaved() {
				return nil
			}
			return m.quit()
		}
		for _, b := range m.bufs {
			m.dropRecovery(b)
		}
		return m.quit()
	case "qa", "quit-all":
		if !m.checkUnsaved() {
			return nil
		}
		return m.quit()
	case "vs", "vsplit", "sp", "hsplit":
		m.split(name == "vs" || name == "vsplit")
		for _, p := range args {
			b, err := m.openFile(p)
			if err != nil {
				m.fail(err.Error())
				return nil
			}
			m.show(b)
		}
	case "qa!", "quit-all!":
		for _, b := range m.bufs {
			m.dropRecovery(b) // the changes are thrown away on purpose
		}
		return m.quit()
	case "incoming-calls", "outgoing-calls", "supertypes", "subtypes":
		return m.hierarchy(name)
	case "lsp-moniker":
		return m.monikers()
	case "reload", "rl":
		m.reloadCommand(false)
	case "reload-all", "rla":
		m.reloadCommand(true)
	case "move", "mv":
		return m.move(strings.Join(args, " "))
	case "lsp-restart":
		return m.restartServers()
	case "lsp-info":
		m.lspInfo()
	case "inlay-hints":
		switch strings.Join(args, " ") {
		case "on":
			m.inlayHints = true
		case "off":
			m.inlayHints = false
		case "":
			m.inlayHints = !m.inlayHints
		default:
			m.fail(":inlay-hints takes on or off")
			return nil
		}
		for _, b := range m.bufs {
			b.hintsAsked = -1 // ask again when turned on
		}
	case "recover":
		m.recover()
	case "recover-discard":
		m.discardRecovery()
	case "o", "open", "e", "edit":
		if len(args) == 0 {
			m.fail("which file? use :open <path>")
			return nil
		}
		var dir string
		for _, p := range args {
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				if dir == "" { // the first folder opens the file picker on it
					dir, _ = filepath.Abs(p)
				}
				continue
			}
			b, err := m.openFile(p)
			if err != nil {
				m.fail(err.Error())
				return nil
			}
			m.show(b)
		}
		if dir != "" {
			return m.filePicker(dir)
		}
	case "bn", "buffer-next":
		m.switchBuffer(1)
	case "bp", "buffer-previous":
		m.switchBuffer(-1)
	case "delete", "rm", "delete!", "rm!":
		return m.deleteCommand(strings.HasSuffix(name, "!"))
	case "bc", "buffer-close", "bc!", "buffer-close!":
		m.closeBuffer(strings.HasSuffix(name, "!"))
	case "wa", "write-all":
		return m.willCreate(m.newFiles(nil, nil), func() tea.Cmd {
			return m.beforeWrite(m.modified(), func() tea.Cmd { m.writeAll(); return nil })
		})
	case "wqa", "xa", "write-quit-all":
		return m.willCreate(m.newFiles(nil, nil), func() tea.Cmd {
			return m.beforeWrite(m.modified(), func() tea.Cmd {
				if m.writeAll() {
					return m.quit()
				}
				return nil
			})
		})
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
		b := m.b
		return m.willCreate(m.newFiles(b, args), func() tea.Cmd {
			return m.beforeWrite([]*buffer{b}, func() tea.Cmd {
				ok := false
				m.on(b, func() { ok = m.write(args) })
				if !ok || m.closeWindow(m.win) {
					return nil
				}
				if m.checkUnsaved() {
					return m.quit()
				}
				return nil
			})
		})
	default:
		if cmd, ok := m.typedCommand(name, args); ok {
			return cmd
		}
		// Every command a key can run can be typed, too.
		// The keys it waits for may be given; those not given it waits for.
		if cmd, ok := editor.CommandByName(name); ok && len(args) <= editor.Takes(cmd) {
			m.b.ed.ExecuteWith(cmd, c.Ctx, args)
			return m.effects() // what it asks of the app, such as a server request
		}
		if pc, ok := m.pluginCommands[name]; ok {
			return m.callPluginCommand(pc, args)
		}
		m.fail(fmt.Sprintf("no command %q%s", name, didYouMean(name, m.commandNames())))
	}
	return nil
}

func (m *Model) write(args []string) bool {
	if busy := m.b.ed.Busy(); busy != "" {
		// its output is still to go in, and the fixes saving makes cannot
		m.fail("Not written: " + busy + " is still running (esc stops it)")
		return false
	}
	force := m.b.force
	m.b.force = false
	renamed := len(args) > 0 && args[0] != m.b.path
	if renamed && !force && fileExists(args[0]) && !samePath(args[0], m.b.path) {
		m.fail(fmt.Sprintf("%s exists; :w! %s replaces it", filepath.Base(args[0]), args[0]))
		return false
	}
	if !renamed && !force && fileExists(m.b.path) {
		if now := stampOf(m.b.path); m.b.changedElsewhere || m.b.stamp.exists && now != m.b.stamp {
			m.fail(filepath.Base(m.b.path) + " changed on disk since hang read it; :w! replaces it, :reload takes its version")
			return false
		}
	}
	if renamed {
		m.dropRecovery(m.b) // the copy is named after the old path
		m.b.path = args[0]
		m.b.ed.Path = m.b.path
		m.b.config = m.editorConfig(m.b.path)
		configure(m.b)
		m.detach(m.b) // the servers of the new name take over
		m.b.lspChecked = false
	}
	if m.b.path == "" && m.b.uri != "" {
		m.fail("the language server provides this document; :w <path> writes a copy")
		return false
	}
	if m.b.path == "" {
		m.fail("no file name, use :w <path>")
		return false
	}
	m.b.ed.Commit()
	m.fixWhitespace(m.b)
	_, statErr := os.Stat(m.b.path)
	data, err := m.b.format().file(m.b.ed.Text().String())
	if err != nil {
		m.fail(err.Error())
		return false
	}
	if err := writeFile(m.b.path, data, force); err != nil {
		m.fail(err.Error())
		return false
	}
	if errors.Is(statErr, os.ErrNotExist) { // a new file
		path, _ := filepath.Abs(m.b.path)
		m.eachClient(func(c *hlsp.Client) { c.DidCreate(path) })
		m.filesChanged(hlsp.FileChange{Path: path, Type: lsp.Created})
	} else {
		m.filesChanged(hlsp.FileChange{Path: m.b.path, Type: lsp.Changed})
	}
	m.b.saved = m.b.ed.Revision()
	m.b.stamp, m.b.changedElsewhere = stampOf(m.b.path), false
	if m.tree != nil { // the file's git mark may change
		m.tree.gitChanged()
	}
	m.dropRecovery(m.b)
	m.didSave(m.b)
	m.queueEvent("save", m.b)
	m.b.baseState = baseUnknown
	if m.b.commitIn != "" {
		m.commitPending = m.b
	}
	m.message = fmt.Sprintf("%q written, %dL %dB", filepath.Base(m.b.path), m.b.ed.Text().LenLines(), m.b.ed.Text().Len())
	if m.saveNote != "" { // what went wrong on the way, which the write would hide
		m.fail(m.message + "; " + m.saveNote)
		m.saveNote = ""
	}
	return true
}

// on runs fn with b as the current buffer, for work that waited and may
// find another buffer shown.
func (m *Model) on(b *buffer, fn func()) {
	current := m.b
	m.b = b
	fn()
	if m.bufferIndex(current) >= 0 {
		m.b = current
	}
}

// bufferIndex returns where b is in the buffer list, or -1.
func (m *Model) bufferIndex(b *buffer) int {
	for i, o := range m.bufs {
		if o == b {
			return i
		}
	}
	return -1
}

// modified returns the buffers that :wa writes.
func (m *Model) modified() []*buffer {
	var out []*buffer
	for _, b := range m.bufs {
		if b.path != "" && b.ed.Modified(b.saved) {
			out = append(out, b)
		}
	}
	return out
}

// writeAll saves every modified buffer that has a path.
func (m *Model) writeAll() bool {
	current := m.b
	defer func() { m.b = current }()
	n := 0
	for _, b := range m.bufs {
		if b.path == "" || !b.ed.Modified(b.saved) {
			continue
		}
		m.b = b
		if !m.write(nil) {
			return false
		}
		n++
	}
	m.message = fmt.Sprintf("%d buffers written", n)
	return true
}

// checkUnsaved refuses to go on while buffers have unsaved changes.
func (m *Model) checkUnsaved() bool {
	var names []string
	for _, b := range m.bufs {
		if b.ed.Modified(b.saved) {
			names = append(names, b.name())
		}
	}
	if len(names) == 0 {
		return true
	}
	m.fail(fmt.Sprintf("%s remaining: %s (use :q! to discard them)", counted(len(names), "unsaved buffer", "unsaved buffers"), strings.Join(names, ", ")))
	return false
}

func (b *buffer) name() string {
	if b.term != nil {
		if n := b.term.emu.ScrollOffset(); n > 0 {
			return fmt.Sprintf("[terminal] %s (%d lines back)", b.term.command, n)
		}
		return "[terminal] " + b.term.command
	}
	if b.run != "" {
		return "[run] " + b.run
	}
	if b.title != "" {
		return b.title
	}
	if b.uri != "" {
		return b.uri
	}
	if b.path == "" {
		return "[scratch]"
	}
	return shownPath(b.path)
}

// shownPath is path as it is shown: from the working folder when it is
// inside it, else as it is. A buffer keeps the path it was opened with,
// which is absolute when a language server or debugger named the file.
func shownPath(path string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	wd, err := os.Getwd()
	if err != nil {
		return path
	}
	return relativeTo(wd, path)
}

// relativeTo is path from the folder dir when it is inside it, else path.
func relativeTo(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return rel
}

// switchBuffer shows the buffer delta places along the list, wrapping.
func (m *Model) switchBuffer(delta int) {
	n := len(m.bufs)
	for i, b := range m.bufs {
		if b == m.b {
			m.show(m.bufs[((i+delta)%n+n)%n])
			return
		}
	}
}

// closeBuffer closes the shown buffer, refusing unsaved changes unless
// forced. Closing the last buffer leaves an empty scratch buffer.
func (m *Model) closeBuffer(force bool) {
	if !force && m.b.ed.Modified(m.b.saved) {
		m.fail("unsaved changes, use :buffer-close! to discard them")
		return
	}
	for i, b := range m.bufs {
		if b != m.b {
			continue
		}
		m.dropRecovery(b)
		m.rememberPosition(b)
		m.detach(b)
		if b.term != nil {
			b.term.stop()
		}
		m.stopShellsOf(b)
		m.bufs = append(m.bufs[:i:i], m.bufs[i+1:]...)
		var next *buffer
		if len(m.bufs) == 0 {
			next = m.addBuffer("", "")
		} else {
			next = m.bufs[max(i-1, 0)]
		}
		// Every window that showed it shows the next buffer instead.
		for _, w := range m.windows() {
			delete(w.scrolls, b)
			if w.b == b {
				w.b, w.top, w.left, w.topRow = next, 0, 0, 0
				if s, ok := w.scrolls[next]; ok {
					w.top, w.left = min(s[0], max(next.ed.Text().LenLines()-1, 0)), s[1]
				}
			}
		}
		m.focus(m.win)
		return
	}
}

func (m *Model) fail(msg string) { m.message, m.isError = msg, true }

func (m *Model) quit() tea.Cmd {
	m.quitting = true
	m.stopServers()
	return tea.Quit
}

// textHeight is the number of rows for the focused window's text.
func (m *Model) textHeight() int {
	m.layout()
	return max(m.win.h-1, 1)
}

// scroll keeps the primary cursor of the focused window on screen.
func (m *Model) scroll() {
	if m.win == nil {
		return
	}
	w := m.win
	h := m.textHeight()
	w.b.ed.RevealSelection() // what the cursor moved to is never folded away
	t := w.b.ed.Text()
	pos := w.b.ed.Selection().PrimaryRange().Cursor(t)
	line := t.ByteToLine(pos)
	mg := m.margin(h)
	if wrap := m.wrapWidth(w); wrap > 0 {
		m.scrollWrapped(w, line, pos, h, mg, wrap)
		return
	}
	if len(w.b.ed.Folds()) > 0 {
		m.scrollFolded(w, line, h, mg)
	} else {
		w.topRow = 0
		if line < w.top+mg {
			w.top = max(line-mg, 0)
		}
		if line >= w.top+h-mg {
			w.top = line - h + mg + 1
		}
	}
	w.top = max(0, min(w.top, t.LenLines()-1))

	col := w.b.visualColumn(pos) + m.hintWidth(w.b, t.LineStart(line), pos)
	tw := max(w.w-gutterWidth(w.b), 1)
	if col < w.left {
		w.left = col
	}
	if col >= w.left+tw {
		w.left = col - tw + 1
	}
}
