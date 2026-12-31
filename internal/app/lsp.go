package app

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/editor"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
)

// server is a language server for one root, running or not.
type server struct {
	cfg    hlsp.ServerConfig
	root   string
	client *hlsp.Client // nil while starting or after it exited
	err    error
	// restarts counts restarts after crashes, for the growing delay;
	// started is when the running client started.
	restarts int
	started  time.Time
	docs     []*document
	log      []string
	// progress is the work the server reports, by token, oldest first.
	progress []*progress
	// status is what GitHub Copilot's server last said of itself.
	status hlsp.Status
	// focused is the document Copilot's server was told is shown, "" for
	// none; told is set once it was told anything.
	focused string
	told    bool
}

// progress is one piece of work a server reports.
type progress struct {
	token, title, message string
	percentage            *uint32
}

// document is a buffer as one server knows it.
type document struct {
	srv  *server
	b    *buffer
	uri  string
	lang string
	open bool
	// version is the last version sent; sent remembers the texts of recent
	// versions, to place diagnostics computed for them.
	version int32
	sent    []sentText
	diags   []editor.Diagnostic
	// raw are the diagnostics as the server sent them, one for each of
	// diags, which were placed in the text of editor version diagsAt.
	raw     []lsp.Diagnostic
	diagsAt int
	// pulled is the version last asked for with pull diagnostics, -1 to
	// ask again; pulling is set while a request runs; resultID is the
	// server's id of the last report.
	pulled   int32
	pulling  bool
	resultID string
}

type sentText struct {
	version int32
	editor  int // the editor version it was
	text    text.Rope
}

const (
	maxSent      = 32
	maxLog       = 500
	maxRestarts  = 5
	startTimeout = 30 * time.Second
	// stableServer is how long a server runs before its crashes count
	// afresh.
	stableServer = 5 * time.Minute
)

type (
	lspStarted struct {
		srv    *server
		client *hlsp.Client
		err    error
	}
	lspEvent   struct{ ev any }
	lspRestart struct{ srv *server }
)

// attachServers finds the servers of buffers not yet attached and starts
// those not running.
func (m *Model) attachServers() tea.Cmd {
	var cmds []tea.Cmd
	for _, b := range m.bufs {
		if b.lspChecked || b.path == "" {
			continue
		}
		b.lspChecked = true
		// Servers for the file's language come first, so that they answer
		// what only one server is asked; servers of every file follow.
		configs := slices.Clone(m.serverConfigs)
		slices.SortStableFunc(configs, func(a, c hlsp.ServerConfig) int {
			return cmp.Compare(boolInt(a.Global()), boolInt(c.Global()))
		})
		for _, cfg := range configs {
			lang, ok := cfg.LanguageID(b.path)
			if !ok || b.hasServer(cfg.Name) || !cfg.Installed() {
				continue
			}
			if lang == "" {
				lang = hlsp.DetectLanguageID(b.path, m.serverConfigs)
			}
			root := hlsp.Root(b.path, cfg.RootMarkers)
			key := cfg.Name + "\x00" + root
			srv := m.servers[key]
			if srv == nil {
				srv = &server{cfg: cfg, root: root}
				m.servers[key] = srv
				cmds = append(cmds, m.startServer(srv))
			}
			d := &document{srv: srv, b: b, uri: hlsp.URI(b.path), lang: lang}
			srv.docs = append(srv.docs, d)
			b.docs = append(b.docs, d)
			if srv.client != nil {
				m.openDocument(d)
			}
		}
		// Servers found later (:lsp-restart) keep servers of every file
		// last.
		slices.SortStableFunc(b.docs, func(x, y *document) int {
			return cmp.Compare(boolInt(x.srv.cfg.Global()), boolInt(y.srv.cfg.Global()))
		})
	}
	return tea.Batch(cmds...)
}

// hasServer reports whether a server of the name serves b.
func (b *buffer) hasServer(name string) bool {
	for _, d := range b.docs {
		if d.srv.cfg.Name == name {
			return true
		}
	}
	return false
}

func (m *Model) startServer(srv *server) tea.Cmd {
	cfg, root, events := srv.cfg, srv.root, m.lspEvents
	for name := range m.clientCommands {
		if !slices.Contains(hlsp.ClientCommands, name) {
			cfg.Commands = append(cfg.Commands, name)
		}
	}
	slices.Sort(cfg.Commands)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
		defer cancel()
		c, err := hlsp.Start(ctx, cfg, root, events)
		return lspStarted{srv, c, err}
	}
}

func (m *Model) lspStarted(msg lspStarted) tea.Cmd {
	srv := msg.srv
	if msg.err != nil {
		srv.err = msg.err
		m.fail(oneLine(msg.err.Error()))
		return nil
	}
	if m.quitting {
		go msg.client.Close(context.Background())
		return nil
	}
	srv.client, srv.err, srv.started = msg.client, nil, time.Now()
	for _, d := range srv.docs {
		m.openDocument(d)
	}
	return m.listen()
}

// listen waits for the next event of any server.
func (m *Model) listen() tea.Cmd {
	if m.listening {
		return nil
	}
	m.listening = true
	ch := m.lspEvents
	return func() tea.Msg { return lspEvent{<-ch} }
}

func (m *Model) openDocument(d *document) {
	t := d.b.ed.Text()
	d.version, d.open = 1, true
	d.sent = []sentText{{1, d.b.ed.Version(), t}}
	d.srv.client.DidOpen(d.uri, d.lang, 1, t.String())
}

// syncDocuments sends the edits made since the last sync to the servers.
func (m *Model) syncDocuments() {
	for _, b := range m.bufs {
		for _, d := range b.docs {
			if !d.open || d.srv.client == nil {
				continue
			}
			last := d.sent[len(d.sent)-1]
			v := b.ed.Version()
			if v == last.editor {
				continue
			}
			now := b.ed.Text()
			var changes []lsp.TextDocumentContentChangeEvent
			if cs, ok := b.ed.ChangesSince(last.editor); ok {
				changes = hlsp.ContentChanges(last.text, cs, d.srv.client.Encoding)
			}
			d.version++
			d.srv.client.DidChange(d.uri, d.version, changes, now.String())
			d.sent = append(d.sent, sentText{d.version, v, now})
			if len(d.sent) > maxSent {
				d.sent = d.sent[len(d.sent)-maxSent:]
			}
		}
	}
}

// didSave tells the servers of b that it was saved.
func (m *Model) didSave(b *buffer) {
	m.syncDocuments()
	for _, d := range b.docs {
		if d.open && d.srv.client != nil {
			d.srv.client.DidSave(d.uri, b.ed.Text().String())
		}
	}
}

// detach closes b's documents on their servers.
func (m *Model) detach(b *buffer) {
	for _, d := range b.docs {
		if d.open && d.srv.client != nil {
			d.srv.client.DidClose(d.uri)
		}
		for i, o := range d.srv.docs {
			if o == d {
				d.srv.docs = append(d.srv.docs[:i:i], d.srv.docs[i+1:]...)
				break
			}
		}
	}
	b.docs = nil
}

func (m *Model) lspEvent(msg lspEvent) tea.Cmd {
	m.listening = false
	var late tea.Cmd // a finished command's wait for its result
	switch ev := msg.ev.(type) {
	case hlsp.Diagnostics:
		m.diagnostics(ev)
	case hlsp.Message:
		m.logTo(m.serverOf(ev.Client), ev.Text)
		// A message a command took is shown with its result; others, as
		// the server's notices, in the message line.
		taken := !ev.Log && m.commandSaid(ev)
		if !ev.Log && !taken && ev.Type <= lsp.Info && !m.isError {
			name := ev.Client.Config.Name
			if ev.Type == lsp.Error {
				m.fail(name + ": " + oneLine(ev.Text))
			} else {
				m.message = name + ": " + oneLine(ev.Text)
			}
		}
	case hlsp.Progress:
		if srv := m.serverOf(ev.Client); srv != nil {
			srv.updateProgress(ev)
		}
		late = m.commandProgress(ev)
	case hlsp.Ask:
		m.ask(ev)
	case hlsp.ShowDocument:
		ev.Reply <- m.showDocument(ev)
	case hlsp.Status:
		m.copilotStatus(ev)
	case hlsp.Refresh:
		for _, b := range m.bufs {
			for _, d := range b.docs {
				if d.srv.client == ev.Client {
					b.semAsked, b.hintsAsked, b.lensAsked, b.foldsAsked = -1, -1, -1, -1
					b.semRange = [3]int{-1}
					d.pulled = -1
				}
			}
		}
	case hlsp.ApplyEdit:
		err := m.applyWorkspaceEdit(ev.Client, ev.Edit)
		if err != nil {
			m.fail(ev.Client.Config.Name + ": " + err.Error())
		}
		ev.Reply <- err
	case hlsp.ContentRefresh:
		return tea.Batch(m.refreshContent(ev), m.listen())
	case hlsp.Exited:
		m.dropAsks(ev.Client)
		if cmd := m.serverExited(ev); cmd != nil {
			return tea.Batch(cmd, m.listen())
		}
	}
	return tea.Batch(late, m.listen())
}

func (m *Model) serverOf(c *hlsp.Client) *server {
	for _, srv := range m.servers {
		if srv.client == c {
			return srv
		}
	}
	return nil
}

func (m *Model) serverExited(ev hlsp.Exited) tea.Cmd {
	srv := m.serverOf(ev.Client)
	if srv == nil {
		return nil // stopped on purpose
	}
	srv.client = nil
	for _, d := range srv.docs {
		d.open, d.diags = false, nil
		m.applyDiagnostics(d.b)
	}
	if m.quitting || ev.Err == nil {
		return nil
	}
	srv.err = ev.Err
	if time.Since(srv.started) > stableServer {
		srv.restarts = 0 // a crash now and then is no crash loop
	}
	if srv.restarts >= maxRestarts {
		m.fail(fmt.Sprintf("%s keeps crashing, use :lsp-restart: %s", srv.cfg.Name, oneLine(ev.Err.Error())))
		return nil
	}
	delay := time.Second << srv.restarts
	srv.restarts++
	m.fail(fmt.Sprintf("%s crashed, restarting in %s: %s", srv.cfg.Name, delay, oneLine(ev.Err.Error())))
	return tea.Tick(delay, func(time.Time) tea.Msg { return lspRestart{srv} })
}

// diagnostics places a server's report: positions are read in the text of
// the version they were computed for, then moved through later edits.
func (m *Model) diagnostics(ev hlsp.Diagnostics) {
	path := hlsp.Path(ev.URI)
	if b := m.bufferOf(path); b == nil || len(b.docs) == 0 {
		if m.farDiags == nil {
			m.farDiags = map[string]farDiagnostics{}
		}
		if len(ev.Items) == 0 {
			delete(m.farDiags, ev.URI)
		} else {
			m.farDiags[ev.URI] = farDiagnostics{ev.Client, ev.Items}
		}
		return
	}
	for _, b := range m.bufs {
		for _, d := range b.docs {
			if d.srv.client != ev.Client || !d.open || !samePath(path, b.path) {
				continue
			}
			base := d.sent[len(d.sent)-1]
			if ev.Version != 0 {
				found := false
				for _, s := range d.sent {
					if s.version == ev.Version {
						base, found = s, true
					}
				}
				if !found {
					return // too old to place
				}
			}
			cs, ok := b.ed.ChangesSince(base.editor)
			if !ok {
				return
			}
			enc := ev.Client.Encoding
			d.diags, d.raw, d.diagsAt = d.diags[:0], ev.Items, b.ed.Version()
			for _, item := range ev.Items {
				from := cs.MapPos(hlsp.Offset(base.text, item.Range.Start, enc), text.After)
				to := cs.MapPos(hlsp.Offset(base.text, item.Range.End, enc), text.Before)
				msg := ""
				if item.Message.String != nil {
					msg = *item.Message.String
				} else if item.Message.MarkupContent != nil {
					msg = item.Message.MarkupContent.Value
				}
				sev := editor.Severity(item.Severity)
				if sev == 0 {
					sev = editor.SeverityError
				}
				d.diags = append(d.diags, editor.Diagnostic{From: from, To: max(from, to), Severity: sev, Message: msg, Source: item.Source})
			}
			m.applyDiagnostics(b)
		}
	}
}

// applyDiagnostics gives the editor the diagnostics of all b's servers.
func (m *Model) applyDiagnostics(b *buffer) {
	var all []editor.Diagnostic
	for _, d := range b.docs {
		all = append(all, d.diags...)
	}
	b.ed.SetDiagnostics(all)
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	if aa == bb {
		return true
	}
	// The same file by another way, such as macOS's /var and
	// /private/var, which agents and servers give resolved.
	if filepath.Base(aa) != filepath.Base(bb) {
		return false
	}
	ra, errA := filepath.EvalSymlinks(aa)
	rb, errB := filepath.EvalSymlinks(bb)
	return errA == nil && errB == nil && ra == rb
}

// restartServers restarts the servers of the shown buffer.
//
// Servers installed since the buffers were opened are looked for again
// and started.
func (m *Model) restartServers() tea.Cmd {
	var cmds []tea.Cmd
	before := len(m.b.docs)
	for _, d := range m.b.docs {
		srv := d.srv
		if c := srv.client; c != nil {
			srv.client = nil // its exit is expected
			go c.Close(context.Background())
		}
		srv.restarts = 0
		for _, o := range srv.docs {
			o.open, o.diags = false, nil
			m.applyDiagnostics(o.b)
		}
		cmds = append(cmds, m.startServer(srv))
	}
	for _, b := range m.bufs {
		b.lspChecked = false
	}
	cmds = append(cmds, m.attachServers())
	var found []string
	for _, d := range m.b.docs {
		if d.srv.client == nil && !slices.Contains(found, d.srv.cfg.Name) {
			found = append(found, d.srv.cfg.Name)
		}
	}
	switch {
	case len(m.b.docs) == 0:
		m.fail("no language server for " + m.b.name())
	case len(m.b.docs) > before:
		m.message = "Starting " + strings.Join(found, ", ")
	}
	return tea.Batch(cmds...)
}

// lspInfo describes the shown buffer's servers.
func (m *Model) lspInfo() {
	if len(m.b.docs) == 0 {
		m.message = "no language server for " + m.b.name()
		return
	}
	var parts []string
	for _, d := range m.b.docs {
		state := "starting"
		switch {
		case d.srv.client != nil:
			state = fmt.Sprintf("running, %s positions", d.srv.client.Encoding)
		case d.srv.err != nil:
			state = "failed: " + oneLine(d.srv.err.Error())
		}
		parts = append(parts, fmt.Sprintf("%s in %s: %s", d.srv.cfg.Name, d.srv.root, state))
	}
	sort.Strings(parts)
	m.message = strings.Join(parts, "; ")
}

// stopServers shuts every server down, in parallel, before quitting.
func (m *Model) stopServers() {
	done := make(chan struct{})
	n := 0
	for _, srv := range m.servers {
		if c := srv.client; c != nil {
			srv.client = nil
			n++
			go func() { c.Close(context.Background()); done <- struct{}{} }()
		}
	}
	for i := 0; i < n; i++ {
		<-done
	}
}

func (srv *server) updateProgress(ev hlsp.Progress) {
	i := 0
	for i < len(srv.progress) && srv.progress[i].token != ev.Token {
		i++
	}
	switch ev.Kind {
	case "begin":
		p := &progress{token: ev.Token, title: ev.Title, message: ev.Message, percentage: ev.Percentage}
		if i < len(srv.progress) {
			srv.progress[i] = p
		} else {
			srv.progress = append(srv.progress, p)
		}
	case "report":
		if i < len(srv.progress) {
			if ev.Message != "" {
				srv.progress[i].message = ev.Message
			}
			if ev.Percentage != nil {
				srv.progress[i].percentage = ev.Percentage
			}
		}
	case "end":
		if i < len(srv.progress) {
			srv.progress = append(srv.progress[:i], srv.progress[i+1:]...)
		}
	}
}

// progressLine describes the newest work of the shown buffer's servers, as
// "gopls: Loading packages a.go 50%", or "".
func (m *Model) progressLine() string {
	for _, d := range m.b.docs {
		if n := len(d.srv.progress); n > 0 {
			p := d.srv.progress[n-1]
			line := d.srv.cfg.Name + ": " + p.title
			if p.message != "" {
				line += " " + p.message
			}
			if p.percentage != nil {
				line += fmt.Sprintf(" %d%%", *p.percentage)
			}
			return oneLine(line)
		}
	}
	return ""
}

// showDocument shows a file a server asks for, selecting the range it
// names, or opens an external URI with the system's opener.
func (m *Model) showDocument(ev hlsp.ShowDocument) bool {
	if ev.External {
		if !strings.HasPrefix(ev.URI, "http://") && !strings.HasPrefix(ev.URI, "https://") {
			return false // only web pages: a server must not run files
		}
		open := m.opts.OpenExternal
		if open == nil {
			open = openExternal
		}
		if err := open(ev.URI); err != nil {
			m.fail("cannot open " + ev.URI + ": " + err.Error())
			return false
		}
		return true
	}
	path := hlsp.Path(ev.URI)
	if path == "" {
		return false
	}
	b := m.bufferOf(path)
	if b == nil {
		var err error
		if b, err = m.openFile(path); err != nil {
			m.fail(err.Error())
			return false
		}
	}
	m.show(b)
	if ev.Selection != nil {
		t := b.ed.Text()
		from := hlsp.Offset(t, ev.Selection.Start, ev.Client.Encoding)
		to := hlsp.Offset(t, ev.Selection.End, ev.Client.Encoding)
		b.ed.SetSelection(text.Single(from, max(from, to)).EnsureInvariants(t))
	}
	m.scroll()
	return true
}

// openExternal opens a web page with the system's opener.
func openExternal(uri string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	return exec.Command(name, uri).Start()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// logTo adds a line to a server's log (:lsp-log), keeping the last
// maxLog.
func (m *Model) logTo(srv *server, text string) {
	if srv == nil {
		return
	}
	srv.log = append(srv.log, text)
	if len(srv.log) > maxLog {
		srv.log = srv.log[len(srv.log)-maxLog:]
	}
}

// lspLog is :lsp-log: a read-only buffer with the logs of the shown
// buffer's servers, or of every server when it has none, oldest line
// first. Running it again brings the buffer up to date.
func (m *Model) lspLog() {
	var servers []*server
	for _, d := range m.b.docs {
		if !slices.Contains(servers, d.srv) {
			servers = append(servers, d.srv)
		}
	}
	if len(servers) == 0 {
		for _, srv := range m.servers {
			servers = append(servers, srv)
		}
		slices.SortFunc(servers, func(x, y *server) int { return cmp.Compare(x.cfg.Name+x.root, y.cfg.Name+y.root) })
	}
	if len(servers) == 0 {
		m.fail("no language server is running")
		return
	}
	var sb strings.Builder
	for i, srv := range servers {
		if i > 0 {
			sb.WriteString("\n")
		}
		state := "running"
		switch {
		case srv.err != nil:
			state = "failed: " + srv.err.Error()
		case srv.client == nil:
			state = "not running"
		}
		fmt.Fprintf(&sb, "── %s (%s) in %s, %s\n", srv.cfg.Name, strings.Join(srv.cfg.Command, " "), displayPath(srv.root), state)
		if len(srv.log) == 0 {
			sb.WriteString("(nothing logged)\n")
		}
		for _, line := range srv.log {
			sb.WriteString(strings.TrimRight(line, "\n") + "\n")
		}
	}
	var b *buffer
	for _, o := range m.bufs {
		if o.title == "[log] language servers" {
			b = o
		}
	}
	if b == nil {
		b = m.addBuffer("", "")
		b.title = "[log] language servers"
		b.ed.ReadOnly = true
	}
	m.setOutput(b, sb.String(), true)
	m.show(b)
}

// maxMessages is how many status line messages :log-open keeps.
const maxMessages = 1000

// logMessage records the status line's message when it is new.
func (m *Model) logMessage() {
	if m.message == m.logged {
		return
	}
	m.logged = m.message
	if m.message == "" {
		return
	}
	line := time.Now().Format("15:04:05") + "  " + m.message
	if m.isError {
		line = time.Now().Format("15:04:05") + "  error: " + m.message
	}
	m.messages = append(m.messages, line)
	if len(m.messages) > maxMessages {
		m.messages = m.messages[len(m.messages)-maxMessages:]
	}
}

// logOpen is :log-open: the status line's messages so far, oldest first,
// in a read-only buffer, brought up to date when run again.
func (m *Model) logOpen() {
	var b *buffer
	for _, o := range m.bufs {
		if o.title == "[log] messages" {
			b = o
		}
	}
	if b == nil {
		b = m.addBuffer("", "")
		b.title = "[log] messages"
		b.ed.ReadOnly = true
	}
	text := strings.Join(m.messages, "\n")
	if text == "" {
		text = "(no messages yet)"
	}
	m.setOutput(b, text+"\n", true)
	m.show(b)
}
