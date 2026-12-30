package editor

// Effect is a request a command makes of the program around the editor,
// for work the editor cannot do itself: opening the command line, saving,
// quitting. The program takes effects after every key with TakeEffects.
type Effect any

// Emit queues an effect for the program.
func (e *Editor) Emit(eff Effect) { e.effects = append(e.effects, eff) }

// TakeEffects returns the queued effects and clears the queue.
func (e *Editor) TakeEffects() []Effect {
	effs := e.effects
	e.effects = nil
	return effs
}

// Revision identifies the committed state of the document; it changes with
// every commit, undo and redo. Modified compares it with a saved revision.
func (e *Editor) Revision() int { return e.history.Current() }

// Modified reports whether the document differs from the given saved
// revision, counting changes not yet committed.
func (e *Editor) Modified(saved int) bool { return e.pending != nil || e.Revision() != saved }

// CommandMode opens the ":" prompt; the program runs what is typed.
var CommandMode = &Action{Name: "command-mode", Help: "Enter command mode", Run: func(e *Editor, c Ctx) {
	e.OpenPrompt(":", func(e *Editor, line string) { e.Emit(CommandLine{Line: line}) })
}}

// CallPlugin asks the program to run a plugin command. Plugin is whatever
// the program bound; the editor does not look inside.
type CallPlugin struct {
	Plugin any
	Ctx    Ctx
	// Filled are the answers asked for so far, by the field they fill.
	Filled map[int]string
}

// CallBuiltin asks the program to carry out a built-in command written
// in Zirric (hang.builtinCommands), with the keys' count and register.
type CallBuiltin struct {
	Name string
	Ctx  Ctx
}

// builtinAction is a built-in command hang carries out in Zirric.
func builtinAction(name, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) {
		e.Emit(CallBuiltin{Name: name, Ctx: c})
	}}
}

// builtinChange is a built-in command hang carries out in Zirric that
// leaves select mode, as the case changes do.
func builtinChange(name, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) {
		e.Emit(CallBuiltin{Name: name, Ctx: c})
		e.exitSelectMode()
	}}
}

// PluginAction returns an action that asks the program to run plugin.
func PluginAction(name, help string, plugin any) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) {
		e.Emit(CallPlugin{Plugin: plugin, Ctx: c})
	}}
}

// SwitchBuffer asks the program to show another buffer, Delta places along
// its list.
type SwitchBuffer struct{ Delta int }

// OpenPicker asks the program for a picker: "files" or "buffers".
type OpenPicker struct{ Kind string }

var (
	GotoNextBuffer = &Action{Name: "buffer-next", Help: "Goto next buffer", Run: func(e *Editor, c Ctx) {
		e.Emit(SwitchBuffer{Delta: c.Count})
	}}
	GotoPreviousBuffer = &Action{Name: "buffer-previous", Help: "Goto previous buffer", Run: func(e *Editor, c Ctx) {
		e.Emit(SwitchBuffer{Delta: -c.Count})
	}}
	FilePicker = &Action{Name: "file-picker", Help: "Open file picker", Run: func(e *Editor, c Ctx) {
		e.Emit(OpenPicker{Kind: "files"})
	}}
	BufferPicker = &Action{Name: "buffer-picker", Help: "Open buffer picker", Run: func(e *Editor, c Ctx) {
		e.Emit(OpenPicker{Kind: "buffers"})
	}}
	FilePickerInCurrentDirectory = pickerAction("file-picker-in-current-buffer-directory", "files_here", "Open file picker at current buffer's directory")
	JumplistPicker               = pickerAction("jumplist-picker", "jumps", "Open jumplist picker")
	LastPicker                   = pickerAction("last-picker", "last", "Open last picker")
	CommandPalette               = pickerAction("command-palette", "commands", "Open command palette")
	FileExplorer                 = pickerAction("file-explorer", "explorer", "Open file explorer in workspace root")
	FileTree                     = pickerAction("file-tree", "file-tree", "Show the file tree, focus it, or hide it")
	FileExplorerInCurrentBuffer  = pickerAction("file-explorer-in-current-buffer-directory", "explorer_here", "Open file explorer at current buffer's directory")
	GlobalSearch                 = pickerAction("global-search", "global-search", "Global search in workspace folder")
	ChangedFilePicker            = pickerAction("changed-file-picker", "changed_files", "Open changed file picker")
	RecentFilePicker             = pickerAction("recent-file-picker", "recent", "Open recently used file picker")
)

// WindowCommand asks the program to split, close or move between windows.
type WindowCommand struct {
	Name  string
	Count int // how many times, for resizing
}

func windowAction(name, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(WindowCommand{name, max(c.Count, 1)}) }}
}

var (
	VSplit               = windowAction("vsplit", "Vertical right split")
	HSplit               = windowAction("hsplit", "Horizontal bottom split")
	GotoLastAccessedFile = windowAction("goto-last-accessed-file", "Goto last accessed file")
	GotoLastModifiedFile = windowAction("goto-last-modified-file", "Goto last modified file")
	RotateView           = windowAction("rotate-view", "Goto next window")
	WClose               = windowAction("wclose", "Close window")
	WOnly                = windowAction("wonly", "Close windows except current")
	JumpViewLeft         = windowAction("jump-view-left", "Jump to left split")
	JumpViewDown         = windowAction("jump-view-down", "Jump to split below")
	JumpViewUp           = windowAction("jump-view-up", "Jump to split above")
	JumpViewRight        = windowAction("jump-view-right", "Jump to right split")
	SwapViewLeft         = windowAction("swap-view-left", "Swap with left split")
	SwapViewDown         = windowAction("swap-view-down", "Swap with split below")
	SwapViewUp           = windowAction("swap-view-up", "Swap with split above")
	SwapViewRight        = windowAction("swap-view-right", "Swap with right split")
	TransposeView        = windowAction("transpose-view", "Transpose splits")
	GrowViewWidth        = windowAction("grow-view-width", "Widen the window by a column")
	ShrinkViewWidth      = windowAction("shrink-view-width", "Narrow the window by a column")
	GrowViewHeight       = windowAction("grow-view-height", "Heighten the window by a row")
	ShrinkViewHeight     = windowAction("shrink-view-height", "Lower the window by a row")
	EqualizeViews        = windowAction("equalize-views", "Make all windows the same size")
	HSplitNew            = windowAction("hsplit-new", "Horizontal bottom split scratch buffer")
	VSplitNew            = windowAction("vsplit-new", "Vertical right split scratch buffer")
)

// Scroll asks the program to move the view of the focused window, which
// only it knows the size of: page-up, page-down, half-page-up,
// half-page-down, page-cursor-up, page-cursor-down, page-cursor-half-up,
// page-cursor-half-down, scroll-up, scroll-down (Count lines),
// align-view-top, align-view-center, align-view-bottom or
// align-view-middle.
type Scroll struct {
	Name  string
	Count int
}

func scrollAction(name, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(Scroll{name, c.Count}) }}
}

var (
	PageUp             = scrollAction("page-up", "Move page up")
	PageDown           = scrollAction("page-down", "Move page down")
	HalfPageUp         = scrollAction("half-page-up", "Move half page up")
	HalfPageDown       = scrollAction("half-page-down", "Move half page down")
	PageCursorUp       = scrollAction("page-cursor-up", "Move page and cursor up")
	PageCursorDown     = scrollAction("page-cursor-down", "Move page and cursor down")
	PageCursorHalfUp   = scrollAction("page-cursor-half-up", "Move page and cursor half up")
	PageCursorHalfDown = scrollAction("page-cursor-half-down", "Move page and cursor half down")
	ScrollUp           = scrollAction("scroll-up", "Scroll view up")
	ScrollDown         = scrollAction("scroll-down", "Scroll view down")
	AlignViewTop       = scrollAction("align-view-top", "Align view top")
	AlignViewCenter    = scrollAction("align-view-center", "Align view center")
	AlignViewBottom    = scrollAction("align-view-bottom", "Align view bottom")
	AlignViewMiddle    = scrollAction("align-view-middle", "Align view middle")
	GotoWindowTop      = scrollAction("goto-window-top", "Goto window top")
	GotoWindowCenter   = scrollAction("goto-window-center", "Goto window center")
	GotoWindowBottom   = scrollAction("goto-window-bottom", "Goto window bottom")
)

// LSPRequest asks the program to send a language server request about the
// primary cursor: "definition", "declaration", "type_definition",
// "implementation", "references" or "hover".
type LSPRequest struct{ Name string }

func lspAction(name, request, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(LSPRequest{request}) }}
}

var (
	GotoDefinition     = lspAction("goto-definition", "definition", "Goto definition")
	GotoDeclaration    = lspAction("goto-declaration", "declaration", "Goto declaration")
	GotoTypeDefinition = lspAction("goto-type-definition", "type_definition", "Goto type definition")
	GotoImplementation = lspAction("goto-implementation", "implementation", "Goto implementation")
	GotoReference      = lspAction("goto-reference", "references", "Goto references")
	Hover              = lspAction("hover", "hover", "Show docs for item under cursor")
	CodeLens           = lspAction("code-lens", "code-lens", "Run a code lens on the line")
	SelectReferences   = lspAction("select-references-to-symbol-under-cursor", "select_references", "Select symbol references")
)

// Completion asks for the completion menu, as Helix's ctrl+x in insert
// mode does.
var Completion = lspAction("completion", "completion", "Invoke completion popup")

// FormatSelections formats the selections with the language server, as
// Helix's =.
var FormatSelections = lspAction("format-selections", "format-selections", "Format selection")

var (
	RenameSymbol = lspAction("rename-symbol", "rename", "Rename symbol")
	CodeAction   = lspAction("code-action", "code-action", "Perform code action")
)

func pickerAction(name, kind, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(OpenPicker{Kind: kind}) }}
}

var (
	SymbolPicker               = pickerAction("symbol-picker", "symbols", "Open symbol picker")
	WorkspaceSymbolPicker      = pickerAction("workspace-symbol-picker", "workspace_symbols", "Open workspace symbol picker")
	DiagnosticsPicker          = pickerAction("diagnostics-picker", "diagnostics", "Open diagnostic picker")
	WorkspaceDiagnosticsPicker = pickerAction("workspace-diagnostics-picker", "workspace_diagnostics", "Open workspace diagnostic picker")
)

// Suspend asks the program to suspend itself, as ctrl+z in a shell.
type Suspend struct{}

// SuspendAction suspends the program, as Helix's suspend.
var SuspendAction = &Action{Name: "suspend", Help: "Suspend and return to shell", Run: func(e *Editor, c Ctx) { e.Emit(Suspend{}) }}
