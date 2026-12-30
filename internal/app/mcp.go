package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/mcp"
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

// startMCP listens on Options.MCPSocket, if set, and returns the command
// that waits for the first call.
func (m *Model) startMCP() tea.Cmd {
	if m.opts.MCPSocket == "" || m.mcp != nil {
		return nil
	}
	path := m.opts.MCPSocket
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		m.fail("mcp: " + err.Error())
		return nil
	}
	_ = os.Remove(path) // left by a hang that crashed
	l, err := net.Listen("unix", path)
	if err != nil {
		m.fail("mcp: " + err.Error())
		return nil
	}
	_ = os.Chmod(path, 0o600)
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
