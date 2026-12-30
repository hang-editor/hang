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
var CommandMode = &Action{Name: "command_mode", Help: "Enter command mode", Run: func(e *Editor, c Ctx) {
	e.OpenPrompt(":", func(e *Editor, line string) { e.Emit(CommandLine{Line: line}) })
}}

// CallPlugin asks the program to run a plugin command. Plugin is whatever
// the program bound; the editor does not look inside.
type CallPlugin struct {
	Plugin any
	Ctx    Ctx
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
	GotoNextBuffer = &Action{Name: "goto_next_buffer", Help: "Goto next buffer", Run: func(e *Editor, c Ctx) {
		e.Emit(SwitchBuffer{Delta: c.Count})
	}}
	GotoPreviousBuffer = &Action{Name: "goto_previous_buffer", Help: "Goto previous buffer", Run: func(e *Editor, c Ctx) {
		e.Emit(SwitchBuffer{Delta: -c.Count})
	}}
	FilePicker = &Action{Name: "file_picker", Help: "Open file picker", Run: func(e *Editor, c Ctx) {
		e.Emit(OpenPicker{Kind: "files"})
	}}
	BufferPicker = &Action{Name: "buffer_picker", Help: "Open buffer picker", Run: func(e *Editor, c Ctx) {
		e.Emit(OpenPicker{Kind: "buffers"})
	}}
	FilePickerInCurrentDirectory = pickerAction("file_picker_in_current_buffer_directory", "files_here", "Open file picker at current buffer's directory")
	JumplistPicker               = pickerAction("jumplist_picker", "jumps", "Open jumplist picker")
	LastPicker                   = pickerAction("last_picker", "last", "Open last picker")
	CommandPalette               = pickerAction("command_palette", "commands", "Open command palette")
	FileExplorer                 = pickerAction("file_explorer", "explorer", "Open file explorer in workspace root")
	FileTree                     = pickerAction("file_tree", "file_tree", "Show the file tree, focus it, or hide it")
	FileExplorerInCurrentBuffer  = pickerAction("file_explorer_in_current_buffer_directory", "explorer_here", "Open file explorer at current buffer's directory")
	GlobalSearch                 = pickerAction("global_search", "global_search", "Global search in workspace folder")
	ChangedFilePicker            = pickerAction("changed_file_picker", "changed_files", "Open changed file picker")
	RecentFilePicker             = pickerAction("recent_file_picker", "recent", "Open recently used file picker")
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
	GotoLastAccessedFile = windowAction("goto_last_accessed_file", "Goto last accessed file")
	GotoLastModifiedFile = windowAction("goto_last_modified_file", "Goto last modified file")
	RotateView           = windowAction("rotate_view", "Goto next window")
	WClose               = windowAction("wclose", "Close window")
	WOnly                = windowAction("wonly", "Close windows except current")
	JumpViewLeft         = windowAction("jump_view_left", "Jump to left split")
	JumpViewDown         = windowAction("jump_view_down", "Jump to split below")
	JumpViewUp           = windowAction("jump_view_up", "Jump to split above")
	JumpViewRight        = windowAction("jump_view_right", "Jump to right split")
	SwapViewLeft         = windowAction("swap_view_left", "Swap with left split")
	SwapViewDown         = windowAction("swap_view_down", "Swap with split below")
	SwapViewUp           = windowAction("swap_view_up", "Swap with split above")
	SwapViewRight        = windowAction("swap_view_right", "Swap with right split")
	TransposeView        = windowAction("transpose_view", "Transpose splits")
	GrowViewWidth        = windowAction("grow_view_width", "Widen the window by a column")
	ShrinkViewWidth      = windowAction("shrink_view_width", "Narrow the window by a column")
	GrowViewHeight       = windowAction("grow_view_height", "Heighten the window by a row")
	ShrinkViewHeight     = windowAction("shrink_view_height", "Lower the window by a row")
	EqualizeViews        = windowAction("equalize_views", "Make all windows the same size")
	HSplitNew            = windowAction("hsplit_new", "Horizontal bottom split scratch buffer")
	VSplitNew            = windowAction("vsplit_new", "Vertical right split scratch buffer")
)

// Scroll asks the program to move the view of the focused window, which
// only it knows the size of: page_up, page_down, half_page_up,
// half_page_down, page_cursor_up, page_cursor_down, page_cursor_half_up,
// page_cursor_half_down, scroll_up, scroll_down (Count lines),
// align_view_top, align_view_center, align_view_bottom or
// align_view_middle.
type Scroll struct {
	Name  string
	Count int
}

func scrollAction(name, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(Scroll{name, c.Count}) }}
}

var (
	PageUp             = scrollAction("page_up", "Move page up")
	PageDown           = scrollAction("page_down", "Move page down")
	HalfPageUp         = scrollAction("half_page_up", "Move half page up")
	HalfPageDown       = scrollAction("half_page_down", "Move half page down")
	PageCursorUp       = scrollAction("page_cursor_up", "Move page and cursor up")
	PageCursorDown     = scrollAction("page_cursor_down", "Move page and cursor down")
	PageCursorHalfUp   = scrollAction("page_cursor_half_up", "Move page and cursor half up")
	PageCursorHalfDown = scrollAction("page_cursor_half_down", "Move page and cursor half down")
	ScrollUp           = scrollAction("scroll_up", "Scroll view up")
	ScrollDown         = scrollAction("scroll_down", "Scroll view down")
	AlignViewTop       = scrollAction("align_view_top", "Align view top")
	AlignViewCenter    = scrollAction("align_view_center", "Align view center")
	AlignViewBottom    = scrollAction("align_view_bottom", "Align view bottom")
	AlignViewMiddle    = scrollAction("align_view_middle", "Align view middle")
	GotoWindowTop      = scrollAction("goto_window_top", "Goto window top")
	GotoWindowCenter   = scrollAction("goto_window_center", "Goto window center")
	GotoWindowBottom   = scrollAction("goto_window_bottom", "Goto window bottom")
)

// LSPRequest asks the program to send a language server request about the
// primary cursor: "definition", "declaration", "type_definition",
// "implementation", "references" or "hover".
type LSPRequest struct{ Name string }

func lspAction(name, request, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(LSPRequest{request}) }}
}

var (
	GotoDefinition     = lspAction("goto_definition", "definition", "Goto definition")
	GotoDeclaration    = lspAction("goto_declaration", "declaration", "Goto declaration")
	GotoTypeDefinition = lspAction("goto_type_definition", "type_definition", "Goto type definition")
	GotoImplementation = lspAction("goto_implementation", "implementation", "Goto implementation")
	GotoReference      = lspAction("goto_reference", "references", "Goto references")
	Hover              = lspAction("hover", "hover", "Show docs for item under cursor")
	CodeLens           = lspAction("code_lens", "code_lens", "Run a code lens on the line")
	SelectReferences   = lspAction("select_references_to_symbol_under_cursor", "select_references", "Select symbol references")
)

// Completion asks for the completion menu, as Helix's ctrl+x in insert
// mode does.
var Completion = lspAction("completion", "completion", "Invoke completion popup")

// FormatSelections formats the selections with the language server, as
// Helix's =.
var FormatSelections = lspAction("format_selections", "format_selections", "Format selection")

var (
	RenameSymbol = lspAction("rename_symbol", "rename", "Rename symbol")
	CodeAction   = lspAction("code_action", "code_action", "Perform code action")
)

func pickerAction(name, kind, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(OpenPicker{Kind: kind}) }}
}

var (
	SymbolPicker               = pickerAction("symbol_picker", "symbols", "Open symbol picker")
	WorkspaceSymbolPicker      = pickerAction("workspace_symbol_picker", "workspace_symbols", "Open workspace symbol picker")
	DiagnosticsPicker          = pickerAction("diagnostics_picker", "diagnostics", "Open diagnostic picker")
	WorkspaceDiagnosticsPicker = pickerAction("workspace_diagnostics_picker", "workspace_diagnostics", "Open workspace diagnostic picker")
)

// Suspend asks the program to suspend itself, as ctrl+z in a shell.
type Suspend struct{}

// SuspendAction suspends the program, as Helix's suspend.
var SuspendAction = &Action{Name: "suspend", Help: "Suspend and return to shell", Run: func(e *Editor, c Ctx) { e.Emit(Suspend{}) }}
