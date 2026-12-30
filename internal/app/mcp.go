package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/mcp"
	"github.com/hang-editor/hang/internal/text"
)

// mcpServer is hang's MCP server: agents connect to its socket (through
// `hang mcp`) and call tools that read the editor. The tools run on the
// update loop, as calls sent to it.
type mcpServer struct {
	listener net.Listener
	path     string
	calls    chan mcpCall
	cancel   context.CancelFunc
	conns    sync.WaitGroup
}

// mcpCall is a tool call for the update loop to run.
type mcpCall struct {
	run   func(m *Model) (string, error)
	reply chan mcpAnswer
}

type mcpAnswer struct {
	text string
	err  error
}

// syncMCP opens or closes the socket as the mcp option says, after every
// update, so the config and :set may change it at any time.
func (m *Model) syncMCP() tea.Cmd {
	switch {
	case m.mcpOn && m.mcp == nil && !m.mcpFailed:
		return m.startMCP()
	case !m.mcpOn && m.mcp != nil:
		m.closeMCP()
	}
	return nil
}

// startMCP listens on Options.MCPSocket, if set, and returns the command
// that waits for the first call.
func (m *Model) startMCP() tea.Cmd {
	if m.opts.MCPSocket == "" || m.mcp != nil {
		return nil
	}
	path := m.opts.MCPSocket
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		m.mcpFailed = true // not again after every key
		m.fail("mcp: " + err.Error())
		return nil
	}
	_ = os.Remove(path) // left by a hang that crashed
	l, err := net.Listen("unix", path)
	if err != nil {
		m.mcpFailed = true
		m.fail("mcp: " + err.Error())
		return nil
	}
	_ = os.Chmod(path, 0o600)
	// Beside it, the folder this hang works in, for hang mcp to choose.
	root, _ := filepath.Abs(m.opts.Root)
	if info, err := json.Marshal(mcpInstance{Dir: root, PID: os.Getpid()}); err == nil {
		_ = os.WriteFile(path+".json", info, 0o600)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &mcpServer{listener: l, path: path, calls: make(chan mcpCall), cancel: cancel}
	m.mcp = s
	tools := mcpTools(s)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			s.conns.Add(1)
			go func() {
				defer s.conns.Done()
				defer conn.Close()
				go func() { <-ctx.Done(); conn.Close() }()
				_ = mcp.Serve(ctx, conn, conn, mcpInfo, tools)
			}()
		}
	}()
	return s.next()
}

var mcpInfo = mcp.Info{Name: "hang", Version: "1",
	Instructions: "hang is the user's text editor. Its tools read what the user has open, including unsaved changes, what they selected and the language servers' diagnostics."}

// next waits for the next tool call.
func (s *mcpServer) next() tea.Cmd {
	return func() tea.Msg {
		call, ok := <-s.calls
		if !ok {
			return nil
		}
		return call
	}
}

// call runs f on the update loop and waits for its answer.
func (s *mcpServer) call(ctx context.Context, f func(m *Model) (string, error)) (string, error) {
	reply := make(chan mcpAnswer, 1)
	select {
	case s.calls <- mcpCall{f, reply}:
	case <-ctx.Done():
		return "", errors.New("hang is closing")
	}
	select {
	case a := <-reply:
		return a.text, a.err
	case <-ctx.Done():
		return "", errors.New("hang is closing")
	}
}

func (m *Model) mcpCalled(c mcpCall) tea.Cmd {
	text, err := c.run(m)
	c.reply <- mcpAnswer{text, err}
	if m.mcp == nil {
		return nil
	}
	return m.mcp.next()
}

// closeMCP stops listening and ends the agents' connections.
func (m *Model) closeMCP() {
	s := m.mcp
	if s == nil {
		return
	}
	m.mcp = nil
	s.cancel()
	s.listener.Close()
	s.conns.Wait()
	_ = os.Remove(s.path)
	_ = os.Remove(s.path + ".json")
}

// mcpInstance describes a running hang beside its socket.
type mcpInstance struct {
	Dir string `json:"dir"`
	PID int    `json:"pid"`
}

// MCPSocketDir is where running hangs put their sockets: the runtime
// folder, else a folder of the user's in the temporary one.
func MCPSocketDir() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "hang")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("hang-%d", os.Getuid()))
}

// MCPSocket is the socket of the hang with this process id.
func MCPSocket(pid int) string {
	return filepath.Join(MCPSocketDir(), fmt.Sprintf("%d.sock", pid))
}

// findHang picks the running hang for an agent working in dir: the one
// working in dir or the nearest folder above it, else the one started
// last. Sockets nothing listens on, left by a hang that crashed, are
// skipped.
// MCPSocketEnv names the socket of the hang that hang mcp is to read,
// set when hang gives itself to the agent it started: that hang, not
// another one working in the same folder.
const MCPSocketEnv = "HANG_MCP_SOCKET"

// dialHang connects to the hang MCPSocketEnv names, else to the one
// findHang finds.
func dialHang(socketDir, dir string) (net.Conn, error) {
	if path := os.Getenv(MCPSocketEnv); path != "" {
		conn, err := net.Dial("unix", path)
		if err != nil {
			return nil, fmt.Errorf("the hang that started this agent is gone (%v); start hang again", err)
		}
		return conn, nil
	}
	return findHang(socketDir, dir)
}

func findHang(socketDir, dir string) (net.Conn, error) {
	entries, _ := os.ReadDir(socketDir)
	type found struct {
		path  string
		depth int // the length of the folder that holds dir; -1 none
		mod   int64
	}
	var all []found
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sock") {
			continue
		}
		path := filepath.Join(socketDir, e.Name())
		f := found{path: path, depth: -1}
		if info, err := e.Info(); err == nil {
			f.mod = info.ModTime().UnixNano()
		}
		var inst mcpInstance
		if data, err := os.ReadFile(path + ".json"); err == nil && json.Unmarshal(data, &inst) == nil {
			if rel, err := filepath.Rel(inst.Dir, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				f.depth = len(inst.Dir)
			}
		}
		all = append(all, f)
	}
	slices.SortFunc(all, func(a, b found) int {
		if a.depth != b.depth {
			return b.depth - a.depth
		}
		return cmp.Compare(b.mod, a.mod)
	})
	for _, f := range all {
		if conn, err := net.Dial("unix", f.path); err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("hang is not running; start it, then try again")
}

// mcpCallWait is how long `hang mcp` waits for hang to answer a call.
const mcpCallWait = 30 * time.Second

// ServeMCPBridge is `hang mcp`: it speaks MCP with an agent on r and w
// and forwards each tool call to the running hang that works in dir, or
// nearest to it, found anew for each call, so hang may start after the
// agent and restart.
func ServeMCPBridge(ctx context.Context, r io.Reader, w io.Writer, socketDir, dir string) error {
	specs := mcpTools(nil)
	tools := make([]mcp.Tool, len(specs))
	for i, t := range specs {
		name := t.Name
		t.Call = func(ctx context.Context, args json.RawMessage) (string, error) {
			conn, err := dialHang(socketDir, dir)
			if err != nil {
				return "", err
			}
			defer conn.Close()
			ctx, cancel := context.WithTimeout(ctx, mcpCallWait)
			defer cancel()
			text, err := mcp.Call(ctx, conn, name, args)
			if ctx.Err() != nil {
				return "", fmt.Errorf("hang did not answer within %s", mcpCallWait)
			}
			return text, err
		}
		tools[i] = t
	}
	return mcp.Serve(ctx, r, w, mcpInfo, tools)
}

// mcpTools are the tools hang offers agents; each reads the model on the
// update loop.
func mcpTools(s *mcpServer) []mcp.Tool {
	tool := func(name, desc string, props map[string]any, run func(m *Model, args json.RawMessage) (string, error)) mcp.Tool {
		schema := map[string]any{"type": "object", "properties": props}
		if props == nil {
			schema["properties"] = map[string]any{}
		}
		return mcp.Tool{Name: name, Description: desc, InputSchema: schema, Call: func(ctx context.Context, args json.RawMessage) (string, error) {
			return s.call(ctx, func(m *Model) (string, error) { return run(m, args) })
		}}
	}
	pathProp := map[string]any{"path": map[string]any{"type": "string", "description": "The file's path; the file shown when left out."}}
	return []mcp.Tool{
		tool("list_buffers", "List the files open in hang: their paths, which one is shown, and which have unsaved changes.", nil, mcpListBuffers),
		tool("read_buffer", "Read an open file as hang has it, unsaved changes included, with line numbers.", map[string]any{
			"path":      pathProp["path"],
			"from_line": map[string]any{"type": "integer", "description": "The first line to read, from 1."},
			"to_line":   map[string]any{"type": "integer", "description": "The last line to read."},
		}, mcpReadBuffer),
		tool("get_selections", "The user's selections in the file shown: each as line:column ranges with the selected text; the first is the primary one.", nil, mcpSelections),
		tool("open_file", "Show the user a file in hang, at a line: it opens in the focused window, and ctrl+o takes the user back. Use it to point at what you are talking about; it changes no text.", map[string]any{
			"path":   map[string]any{"type": "string", "description": "The file's path."},
			"line":   map[string]any{"type": "integer", "description": "The line, from 1."},
			"column": map[string]any{"type": "integer", "description": "The column, from 1, in characters."},
		}, mcpOpenFile),
		tool("get_diagnostics", "The language servers' errors, warnings and hints for an open file, or for every open file when no path is given.", map[string]any{
			"path": map[string]any{"type": "string", "description": "The file's path; every open file when left out."},
		}, mcpDiagnostics),
	}
}

func mcpListBuffers(m *Model, _ json.RawMessage) (string, error) {
	var out strings.Builder
	for _, b := range m.bufs {
		if b.path == "" || b.panel || b.term != nil {
			continue
		}
		line := mcpPath(b.path)
		if b == m.b {
			line += " (shown)"
		}
		if b.ed.Modified(b.saved) {
			line += " (unsaved changes)"
		}
		out.WriteString(line + "\n")
	}
	if out.Len() == 0 {
		return "no files are open", nil
	}
	return out.String(), nil
}

func mcpReadBuffer(m *Model, raw json.RawMessage) (string, error) {
	args, err := mcp.Args[struct {
		Path     string `json:"path"`
		FromLine int    `json:"from_line"`
		ToLine   int    `json:"to_line"`
	}](raw)
	if err != nil {
		return "", err
	}
	b, err := m.mcpBuffer(args.Path)
	if err != nil {
		return "", err
	}
	t := b.ed.Text()
	lines := t.LenLines()
	if lines > 0 && t.LineStart(lines-1) == t.Len() {
		lines-- // the empty line after the last newline
	}
	from, to := max(args.FromLine, 1), lines
	if args.ToLine > 0 {
		to = min(args.ToLine, lines)
	}
	if from > to {
		return "", fmt.Errorf("%s has %d lines", mcpPath(b.path), lines)
	}
	var out strings.Builder
	for l := from; l <= to; l++ {
		text := strings.TrimRight(t.Slice(t.LineStart(l-1), t.LineEnd(l-1)), "\r\n")
		fmt.Fprintf(&out, "%d\t%s\n", l, text)
	}
	return out.String(), nil
}

func mcpSelections(m *Model, _ json.RawMessage) (string, error) {
	b := m.b
	if b.path == "" {
		return "", errors.New("the window shown has no file")
	}
	t := b.ed.Text()
	sel := b.ed.Selection()
	ranges := append([]int{sel.Primary}, otherIndexes(len(sel.Ranges), sel.Primary)...)
	var out strings.Builder
	fmt.Fprintf(&out, "%s\n", mcpPath(b.path))
	for _, i := range ranges {
		r := sel.Ranges[i]
		from, to := r.From(), r.To()
		fl, fc := mcpLineCol(b.ed, from)
		tl, tc := mcpLineCol(b.ed, to)
		fmt.Fprintf(&out, "%d:%d-%d:%d %q\n", fl, fc, tl, tc, t.Slice(from, to))
	}
	return out.String(), nil
}

func otherIndexes(n, skip int) []int {
	var out []int
	for i := range n {
		if i != skip {
			out = append(out, i)
		}
	}
	return out
}

func mcpDiagnostics(m *Model, raw json.RawMessage) (string, error) {
	args, err := mcp.Args[struct {
		Path string `json:"path"`
	}](raw)
	if err != nil {
		return "", err
	}
	bufs := m.bufs
	if args.Path != "" {
		b, err := m.mcpBuffer(args.Path)
		if err != nil {
			return "", err
		}
		bufs = []*buffer{b}
	}
	var out strings.Builder
	for _, b := range bufs {
		if b.path == "" {
			continue
		}
		for _, d := range b.ed.Diagnostics() {
			l, c := mcpLineCol(b.ed, d.From)
			source := ""
			if d.Source != "" {
				source = " (" + d.Source + ")"
			}
			fmt.Fprintf(&out, "%s:%d:%d: %s: %s%s\n", mcpPath(b.path), l, c, severityName(d.Severity), d.Message, source)
		}
	}
	if out.Len() == 0 {
		return "no diagnostics", nil
	}
	return out.String(), nil
}

func severityName(s editor.Severity) string {
	switch s {
	case editor.SeverityError:
		return "error"
	case editor.SeverityWarning:
		return "warning"
	case editor.SeverityInfo:
		return "info"
	}
	return "hint"
}

// mcpBuffer is the open buffer of path, or the one shown.
func (m *Model) mcpBuffer(path string) (*buffer, error) {
	if path == "" {
		if m.b.path == "" {
			return nil, errors.New("the window shown has no file; name one")
		}
		return m.b, nil
	}
	want, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	for _, b := range m.bufs {
		if abs, err := filepath.Abs(b.path); err == nil && b.path != "" && abs == want {
			return b, nil
		}
	}
	return nil, fmt.Errorf("%s is not open in hang; list_buffers lists the open files", path)
}

// mcpPath is a path as agents get it: absolute.
func mcpPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// mcpLineCol is a position as line and column, both from 1, the column
// counted in characters.
func mcpLineCol(e *editor.Editor, pos int) (int, int) {
	t := e.Text()
	line := t.ByteToLine(pos)
	return line + 1, len([]rune(t.Slice(t.LineStart(line), pos))) + 1
}

func mcpOpenFile(m *Model, raw json.RawMessage) (string, error) {
	args, err := mcp.Args[struct {
		Path   string `json:"path"`
		Line   int    `json:"line"`
		Column int    `json:"column"`
	}](raw)
	if err != nil {
		return "", err
	}
	if args.Path == "" {
		return "", errors.New("open_file needs a path")
	}
	if info, err := os.Stat(args.Path); err != nil || info.IsDir() {
		return "", fmt.Errorf("%s is not a file", args.Path)
	}
	b, err := m.openFile(args.Path)
	if err != nil {
		return "", err
	}
	m.b.ed.PushJump()
	m.show(b)
	line := max(args.Line, 1)
	t := b.ed.Text()
	l := min(line-1, t.LenLines()-1)
	// The column in characters, as agents count them.
	start, end := t.LineStart(l), t.LineEnd(l)
	pos := start
	for i, r := 0, []rune(t.Slice(start, end)); i < max(args.Column, 1)-1 && i < len(r); i++ {
		pos += len(string(r[i]))
	}
	b.ed.SetSelection(text.Single(pos, pos).EnsureInvariants(t))
	b.reveal = true
	m.scroll()
	m.message = "an agent showed " + filepath.Base(args.Path) + fmt.Sprintf(":%d; ctrl+o goes back", l+1)
	return fmt.Sprintf("showing %s at line %d", mcpPath(b.path), l+1), nil
}
