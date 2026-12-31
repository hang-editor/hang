package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/editor"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
	"github.com/hang-editor/hang/internal/ui/picker"
)

// applyWorkspaceEdit makes a server's changes: text edits go into buffers,
// opening files that are not open yet (save them with :wa), and file
// operations happen on disk. It stops at the first change that fails;
// a buffer a shell command keeps from changing refuses the whole edit
// before anything changed, so that a rename is not made in only some files.
func (m *Model) applyWorkspaceEdit(c *hlsp.Client, we hlsp.WorkspaceEdit) error {
	for _, ch := range we.Changes {
		if b := m.bufferOf(hlsp.Path(ch.URI)); b != nil && ch.Kind != "rename" && ch.Kind != "delete" && b.ed.Busy() != "" {
			return fmt.Errorf("nothing edited: %s is still running in %s (esc there stops it)", b.ed.Busy(), filepath.Base(b.path))
		}
	}
	files := map[*buffer]bool{}
	for _, ch := range we.Changes {
		path := hlsp.Path(ch.URI)
		if path == "" {
			return fmt.Errorf("cannot edit %s", ch.URI)
		}
		var err error
		switch ch.Kind {
		case "":
			var b *buffer
			if b, err = m.editDocument(c, path, ch); err == nil {
				files[b] = true
			}
		case "create":
			existed := fileExists(path)
			if err = createFile(path, ch); err == nil {
				if b := m.bufferOf(path); b != nil && existed && ch.Overwrite {
					// The file starts empty, and so does its buffer: the
					// edits that follow write it.
					b.ed.Commit()
					err = b.ed.ApplyEdits([]text.Edit{{From: 0, To: b.ed.Text().Len()}})
					b.stamp, b.changedElsewhere = stampOf(path), false
					files[b] = true
				}
				m.eachClient(func(c *hlsp.Client) { c.DidCreate(path) })
				m.filesChanged(hlsp.FileChange{Path: path, Type: lsp.Created})
			}
		case "rename":
			err = m.renameFile(path, hlsp.Path(ch.NewURI), ch)
		case "delete":
			err = m.deleteFile(path, ch)
		}
		if err != nil {
			return err
		}
	}
	for b := range files {
		b.ed.Commit()
	}
	if len(files) > 0 {
		m.message = "edited " + counted(len(files), "file", "files")
	}
	return nil
}

func (m *Model) editDocument(c *hlsp.Client, path string, ch hlsp.DocumentChange) (*buffer, error) {
	b := m.bufferOf(path)
	if b == nil {
		var err error
		if b, err = m.openFile(path); err != nil {
			return nil, err
		}
	} else if ch.Version != nil {
		for _, d := range b.docs {
			if d.srv.client == c && d.open && d.version != *ch.Version {
				return nil, fmt.Errorf("%s changed since the server computed the edit", filepath.Base(path))
			}
		}
	}
	if err := applyTextEdits(b.ed, ch.Edits, c.Encoding); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return b, nil
}

func createFile(path string, ch hlsp.DocumentChange) error {
	if _, err := os.Stat(path); err == nil {
		if ch.IgnoreIfExists && !ch.Overwrite {
			return nil
		}
		if !ch.Overwrite {
			return fmt.Errorf("%s exists", path)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, nil, 0o644)
}

func (m *Model) renameFile(from, to string, ch hlsp.DocumentChange) error {
	if _, err := os.Stat(to); err == nil {
		if ch.IgnoreIfExists && !ch.Overwrite {
			return nil
		}
		if !ch.Overwrite {
			return fmt.Errorf("%s exists", to)
		}
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	info, _ := os.Stat(from)
	replaced := m.bufferOf(to)
	if err := os.Rename(from, to); err != nil {
		return err
	}
	if replaced != nil && replaced != m.bufferOf(from) {
		// The file it showed is gone, as a deleted one's.
		m.on(replaced, func() { m.closeBuffer(true) })
	}
	dir := info != nil && info.IsDir()
	m.eachClient(func(c *hlsp.Client) { c.DidRename(from, to, dir) })
	m.filesChanged(hlsp.FileChange{Path: from, Type: lsp.Deleted}, hlsp.FileChange{Path: to, Type: lsp.Created})
	moved := func(b *buffer, path string) {
		m.dropRecovery(b)
		m.detach(b)
		b.path, b.ed.Path, b.lspChecked = path, path, false
		b.config = m.editorConfig(path)
		configure(b)
		b.stamp = stampOf(path)
	}
	if b := m.bufferOf(from); b != nil {
		moved(b, to)
	}
	if dir { // the buffers of files in the folder move with it
		for _, b := range m.bufs {
			abs, _ := filepath.Abs(b.path)
			if rest, ok := strings.CutPrefix(abs, from+string(filepath.Separator)); ok && b.path != "" {
				moved(b, filepath.Join(to, rest))
			}
		}
	}
	return nil
}

func (m *Model) deleteFile(path string, ch hlsp.DocumentChange) error {
	info, _ := os.Stat(path)
	defer func() {
		if info != nil {
			if _, gone := os.Stat(path); gone != nil {
				m.eachClient(func(c *hlsp.Client) { c.DidDelete(path, info.IsDir()) })
				m.filesChanged(hlsp.FileChange{Path: path, Type: lsp.Deleted})
			}
		}
	}()
	var err error
	if ch.Recursive {
		err = os.RemoveAll(path)
	} else {
		err = os.Remove(path)
	}
	if err != nil && !(ch.IgnoreIfExists && errors.Is(err, os.ErrNotExist)) {
		return err
	}
	if b := m.bufferOf(path); b != nil {
		m.on(b, func() { m.closeBuffer(true) })
	}
	return nil
}

// serverFor returns the first open document of the shown buffer whose
// server offers method.
func (m *Model) serverFor(method string) *document { return m.serverOfBuffer(m.b, method) }

// serverOfBuffer returns the first open document of b whose server offers
// method.
func (m *Model) serverOfBuffer(b *buffer, method string) *document {
	for _, d := range b.docs {
		if d.open && d.srv.client != nil && d.srv.client.Supports(method) {
			return d
		}
	}
	return nil
}

type (
	lspPrepared struct {
		d           *document
		version     int
		pos         lsp.Position
		placeholder string
		ok          bool
		err         error
	}
	lspEdited struct {
		what   string
		client *hlsp.Client
		edit   hlsp.WorkspaceEdit
		err    error
	}
	lspActions struct {
		client  *hlsp.Client
		actions []hlsp.Action
		err     error
		// lenses are those on the cursor's line, offered first.
		lenses []lens
	}
	lspResolved struct {
		client *hlsp.Client
		action hlsp.Action
		err    error
	}
	lspExecuted struct {
		run *commandRun
		err error
	}
)

// renameSymbol asks the server what is renamed, then for the new name.
func (m *Model) renameSymbol() tea.Cmd {
	d := m.serverFor(hlsp.Rename)
	if d == nil {
		m.fail("no language server offers rename for " + m.b.name())
		return nil
	}
	m.syncDocuments()
	c, uri, version := d.srv.client, d.uri, m.b.ed.Version()
	t := m.b.ed.Text()
	cur := m.b.ed.Selection().PrimaryRange().Cursor(t)
	pos := hlsp.Position(t, cur, c.Encoding)
	word := t.Slice(wordStart(t, cur), wordEnd(t, cur))
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		rng, ph, ok, err := c.PrepareRename(ctx, uri, pos)
		if ok && ph == "" && rng != nil {
			ph = t.Slice(hlsp.Offset(t, rng.Start, c.Encoding), hlsp.Offset(t, rng.End, c.Encoding))
		}
		if ph == "" {
			ph = word
		}
		return lspPrepared{d, version, pos, ph, ok, err}
	}
}

// wordEnd returns where the word that starts before pos ends.
func wordEnd(t text.Rope, pos int) int {
	line := t.ByteToLine(pos)
	s := t.Slice(pos, t.LineEnd(line))
	for i, r := range s {
		if !isWordRune(r) {
			return pos + i
		}
	}
	return pos + len(s)
}

// renameTo is emitted by the rename prompt.
type renameTo struct {
	d       *document
	version int
	pos     lsp.Position
	name    string
}

func (m *Model) lspPrepared(msg lspPrepared) {
	switch {
	case msg.err != nil:
		m.fail("rename: " + oneLine(msg.err.Error()))
	case !msg.ok:
		m.fail("this cannot be renamed")
	case msg.d.b != m.b || m.b.ed.Version() != msg.version:
	default:
		m.b.ed.OpenPromptWith("rename-to:", msg.placeholder, func(e *editor.Editor, name string) {
			e.Emit(renameTo{msg.d, msg.version, msg.pos, name})
		})
	}
}

func (m *Model) rename(r renameTo) tea.Cmd {
	if r.d.b.ed.Version() != r.version {
		m.fail("the text changed; rename again")
		return nil
	}
	c, uri := r.d.srv.client, r.d.uri
	if c == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		we, err := c.Rename(ctx, uri, r.pos, r.name)
		return lspEdited{"rename", c, we, err}
	}
}

func (m *Model) lspEdited(msg lspEdited) {
	if msg.err != nil {
		m.fail(msg.what + ": " + oneLine(msg.err.Error()))
		return
	}
	if len(msg.edit.Changes) == 0 {
		m.message = msg.what + ": nothing to change"
		return
	}
	if err := m.applyWorkspaceEdit(msg.client, msg.edit); err != nil {
		m.fail(msg.what + ": " + err.Error())
	}
}

// codeActions offers what can be done at the primary selection: the
// code lenses on its line, then the code actions there, asked for with
// the diagnostics that touch it.
func (m *Model) codeActions() tea.Cmd {
	lenses := m.lensesOnLine()
	d := m.serverFor(hlsp.CodeAction)
	if d == nil {
		if len(lenses) > 0 {
			m.lspActions(lspActions{lenses: lenses})
			return nil
		}
		m.fail("no language server offers code actions for " + m.b.name())
		return nil
	}
	m.syncDocuments()
	c, uri := d.srv.client, d.uri
	t := m.b.ed.Text()
	r := m.b.ed.Selection().PrimaryRange()
	from, to := r.From(), r.To()
	rng := hlsp.Range(t, from, to, c.Encoding)
	var diags []lsp.Diagnostic
	if cs, ok := m.b.ed.ChangesSince(d.diagsAt); ok {
		for i, dg := range d.diags {
			df, dt := cs.MapPos(dg.From, text.After), cs.MapPos(dg.To, text.Before)
			if df <= to && dt >= from && i < len(d.raw) {
				// Sent where it is now: the text may have changed since.
				dg := d.raw[i]
				dg.Range = hlsp.Range(t, df, max(df, dt), c.Encoding)
				diags = append(diags, dg)
			}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		actions, err := c.CodeActions(ctx, uri, rng, diags)
		return lspActions{c, actions, err, lenses}
	}
}

// actionItem is a code action in the picker.
type actionItem struct {
	client *hlsp.Client
	action hlsp.Action
}

func (m *Model) lspActions(msg lspActions) {
	if msg.err != nil && len(msg.lenses) == 0 {
		m.fail("code actions: " + oneLine(msg.err.Error()))
		return
	}
	if len(msg.actions) == 0 && len(msg.lenses) == 0 {
		m.message = "No actions here."
		return
	}
	// Quick fixes first, preferred ones first among them, disabled last,
	// as Helix sorts them.
	rank := func(a hlsp.Action) int {
		switch {
		case a.Disabled != "":
			return 3
		case a.Kind == "quickfix" && a.Preferred:
			return 0
		case a.Kind == "quickfix":
			return 1
		}
		return 2
	}
	actions := msg.actions
	sort.SliceStable(actions, func(a, b int) bool { return rank(actions[a]) < rank(actions[b]) })
	m.picker, m.pickerKind = picker.New("Actions"), "code_actions"
	m.picker.Ordered = true
	var items []picker.Item
	for _, l := range msg.lenses {
		items = append(items, picker.Item{Label: l.cmd.Title, Value: lensItem{l}})
	}
	for _, a := range actions {
		label := a.Title
		if a.Disabled != "" {
			label += " (" + a.Disabled + ")"
		}
		items = append(items, picker.Item{Label: label, Value: actionItem{msg.client, a}})
	}
	m.picker.SetItems(items)
	if msg.err != nil {
		m.fail("code actions: " + oneLine(msg.err.Error()))
	}
}

// runAction resolves an action's edit if needed, applies it, then runs its
// command.
func (m *Model) runAction(it actionItem) tea.Cmd {
	if it.action.Disabled != "" {
		m.fail(it.action.Title + ": " + it.action.Disabled)
		return nil
	}
	m.syncDocuments()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		a, err := it.client.Resolve(ctx, it.action)
		return lspResolved{it.client, a, err}
	}
}

func (m *Model) lspResolved(msg lspResolved) tea.Cmd {
	if msg.err != nil {
		m.fail("code action: " + oneLine(msg.err.Error()))
		return nil
	}
	if msg.action.Edit != nil {
		if err := m.applyWorkspaceEdit(msg.client, *msg.action.Edit); err != nil {
			m.fail("code action: " + err.Error())
			return nil
		}
	}
	cmd := msg.action.Command
	if cmd == nil {
		return nil
	}
	return m.executeCommand(msg.client, *cmd)
}

// eachClient runs fn for every running server.
func (m *Model) eachClient(fn func(c *hlsp.Client)) {
	for _, srv := range m.servers {
		if srv.client != nil {
			fn(srv.client)
		}
	}
}

type lspWillMove struct {
	b        *buffer
	from, to string
	edits    []clientEdit
	errs     []string
}

type clientEdit struct {
	c  *hlsp.Client
	we *hlsp.WorkspaceEdit
}

// move renames the shown buffer's file, as Helix's :move. Servers that
// ask first get to edit other files (workspace/willRenameFiles), such as
// imports; then the file is renamed and they hear about it.
func (m *Model) move(arg string) tea.Cmd {
	b := m.b
	switch {
	case arg == "":
		m.fail(":move needs the new path")
		return nil
	case b.path == "":
		m.fail("the buffer has no file yet; use :w <path>")
		return nil
	}
	to, err := filepath.Abs(arg)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	from, _ := filepath.Abs(b.path)
	if _, err := os.Stat(to); err == nil {
		m.fail(arg + " exists")
		return nil
	}
	var clients []*hlsp.Client
	m.eachClient(func(c *hlsp.Client) { clients = append(clients, c) })
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		msg := lspWillMove{b: b, from: from, to: to}
		for _, c := range clients {
			we, err := c.WillRename(ctx, from, to, false)
			if err != nil {
				msg.errs = append(msg.errs, err.Error())
			} else if we != nil {
				msg.edits = append(msg.edits, clientEdit{c, we})
			}
		}
		return msg
	}
}

func (m *Model) lspWillMove(msg lspWillMove) {
	var problems []string
	problems = append(problems, msg.errs...)
	for _, e := range msg.edits {
		if err := m.applyWorkspaceEdit(e.c, *e.we); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if _, err := os.Stat(msg.from); err == nil {
		if err := m.renameFile(msg.from, msg.to, hlsp.DocumentChange{}); err != nil {
			m.fail("move: " + err.Error())
			return
		}
	} else {
		// Never written: only the name changes.
		m.dropRecovery(msg.b)
		m.detach(msg.b)
		msg.b.path, msg.b.ed.Path, msg.b.lspChecked = msg.to, msg.to, false
		msg.b.config = m.editorConfig(msg.to)
		configure(msg.b)
	}
	if len(problems) > 0 {
		m.fail("moved, but: " + oneLine(strings.Join(problems, "; ")))
		return
	}
	m.message = "moved to " + displayPath(msg.to)
}

// filesChanged tells the servers that watch them about changes on disk.
func (m *Model) filesChanged(changes ...hlsp.FileChange) {
	for i := range changes {
		if abs, err := filepath.Abs(changes[i].Path); err == nil {
			changes[i].Path = abs
		}
	}
	m.eachClient(func(c *hlsp.Client) { c.FilesChanged(changes...) })
}

// counted is n with its noun, as "1 file" or "3 files".
func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
