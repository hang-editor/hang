package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/text"
)

// mcpSocket is a socket path short enough for macOS, whose limit is
// 104 bytes; t.TempDir's paths are too long.
func mcpSocket(t *testing.T) string {
	dir, err := os.MkdirTemp("", "hm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

func TestMCPTools(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.go": "package a\n\nfunc A() {}\n", "b.txt": "one\ntwo\n"})
	sock := mcpSocket(t)
	m, err := Open([]string{filepath.Join(dir, "a.go"), filepath.Join(dir, "b.txt")}, Options{MCPSocket: sock})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init()) // first: it opens the socket, and its command waits for calls
	sized(m, 60, 12)
	d.press("j j i x esc") // an unsaved change: "xfunc" on line 3
	// "func" selected, after the x at byte 11.
	m.b.ed.SetSelection(text.Single(12, 16).EnsureInvariants(m.b.ed.Text()))
	m.b.ed.SetDiagnostics([]editor.Diagnostic{{From: 0, To: 7, Severity: editor.SeverityWarning, Message: "unused", Source: "vet"}})

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := bufio.NewScanner(conn)
	id := 0
	// call sends a request and pumps the update loop until it is answered.
	call := func(method, params string) map[string]any {
		t.Helper()
		id++
		fmt.Fprintf(conn, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`+"\n", id, method, params)
		got := make(chan map[string]any, 1)
		go func() {
			var a map[string]any
			if r.Scan() {
				_ = json.Unmarshal(r.Bytes(), &a)
			}
			got <- a
			d.msgs <- struct{}{} // wakes d.until, which waits for a message
		}()
		var answer map[string]any
		d.until(method+" answered", func() bool {
			select {
			case answer = <-got:
				return true
			default:
				return false
			}
		})
		return answer
	}
	text := func(a map[string]any) string {
		t.Helper()
		res, _ := a["result"].(map[string]any)
		content, _ := res["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("no content: %v", a)
		}
		return content[0].(map[string]any)["text"].(string)
	}

	if a := call("initialize", `{"protocolVersion":"2025-06-18"}`); a["result"].(map[string]any)["serverInfo"].(map[string]any)["name"] != "hang" {
		t.Errorf("initialize: %v", a)
	}
	tools := call("tools/list", `{}`)["result"].(map[string]any)["tools"].([]any)
	var names []string
	for _, tl := range tools {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if strings.Join(names, " ") != "list_buffers read_buffer get_selections open_file get_diagnostics" {
		t.Errorf("tools %v", names)
	}

	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.txt")
	if got, want := text(call("tools/call", `{"name":"list_buffers"}`)), a+" (shown) (unsaved changes)\n"+b+"\n"; got != want {
		t.Errorf("list_buffers:\n%q\nwant\n%q", got, want)
	}
	if got := text(call("tools/call", `{"name":"read_buffer"}`)); got != "1\tpackage a\n2\t\n3\txfunc A() {}\n" {
		t.Errorf("read_buffer: %q", got)
	}
	if got := text(call("tools/call", `{"name":"read_buffer","arguments":{"path":`+fmt.Sprintf("%q", b)+`,"from_line":2}}`)); got != "2\ttwo\n" {
		t.Errorf("read_buffer b.txt from 2: %q", got)
	}
	if got := text(call("tools/call", `{"name":"get_selections"}`)); got != a+"\n3:2-3:6 \"func\"\n" {
		t.Errorf("get_selections: %q", got)
	}
	if got := text(call("tools/call", `{"name":"get_diagnostics"}`)); got != a+":1:1: warning: unused (vet)\n" {
		t.Errorf("get_diagnostics: %q", got)
	}
	failed := call("tools/call", `{"name":"read_buffer","arguments":{"path":"/no/such/file"}}`)
	if failed["result"].(map[string]any)["isError"] != true || !strings.Contains(text(failed), "is not open in hang") {
		t.Errorf("a file not open: %v", failed)
	}

	// open_file shows a place; ctrl+o goes back.
	if got := text(call("tools/call", `{"name":"open_file","arguments":{"path":`+fmt.Sprintf("%q", b)+`,"line":2,"column":3}}`)); got != "showing "+b+" at line 2" {
		t.Errorf("open_file: %q", got)
	}
	if line, col := cursorLineCol(m); !strings.HasSuffix(m.b.path, "b.txt") || line != 1 || col != 2 {
		t.Errorf("after open_file: %s %d:%d", m.b.path, line, col)
	}
	d.press("ctrl+o")
	if !strings.HasSuffix(m.b.path, "a.go") {
		t.Errorf("ctrl+o went to %s", m.b.path)
	}
	if missing := call("tools/call", `{"name":"open_file","arguments":{"path":"/no/such/file"}}`); missing["result"].(map[string]any)["isError"] != true {
		t.Errorf("a missing file: %v", missing)
	}

	m.Close()
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Errorf("the socket is left after closing: %v", err)
	}
}

func TestMCPBridge(t *testing.T) {
	sockets := filepath.Dir(mcpSocket(t))
	project := writeFiles(t, map[string]string{"main.go": "package main\n"})
	other := writeFiles(t, map[string]string{"notes.txt": "elsewhere\n"})
	open := func(dir, file, sock string) (*Model, *driver) {
		m, err := Open([]string{filepath.Join(dir, file)}, Options{MCPSocket: filepath.Join(sockets, sock), Root: dir})
		if err != nil {
			t.Fatal(err)
		}
		d := drive(t, m)
		d.run(m.Init())
		sized(m, 40, 8)
		return m, d
	}
	m1, d1 := open(project, "main.go", "1.sock")
	defer m1.Close()
	m2, d2 := open(other, "notes.txt", "2.sock")
	defer m2.Close()
	// A socket left by a hang that crashed is skipped.
	if err := os.WriteFile(filepath.Join(sockets, "3.sock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	// The agent works in a folder of the project's.
	agentDir := filepath.Join(project, "sub")
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() { _ = ServeMCPBridge(context.Background(), inR, outW, sockets, agentDir); outW.Close() }()
	defer inW.Close()
	out := bufio.NewScanner(outR)
	ask := func(d *driver, line string) map[string]any {
		t.Helper()
		fmt.Fprintln(inW, line)
		got := make(chan map[string]any, 1)
		go func() {
			var a map[string]any
			if out.Scan() {
				_ = json.Unmarshal(out.Bytes(), &a)
			}
			got <- a
			d.msgs <- struct{}{}
		}()
		var a map[string]any
		d.until("the answer", func() bool {
			select {
			case a = <-got:
				return true
			default:
				return false
			}
		})
		return a
	}
	ask(d1, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	a := ask(d1, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_buffers"}}`)
	text := a["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.HasPrefix(text, filepath.Join(project, "main.go")) {
		t.Errorf("the bridge reached the wrong hang: %q", text)
	}
	_ = d2

	// Pinned to a socket, as for the agent a hang started, the bridge
	// reads that hang, wherever the agent works.
	t.Setenv(MCPSocketEnv, filepath.Join(sockets, "2.sock"))
	pinR, pinW := io.Pipe()
	pinOutR, pinOutW := io.Pipe()
	go func() { _ = ServeMCPBridge(context.Background(), pinR, pinOutW, sockets, agentDir); pinOutW.Close() }()
	defer pinW.Close()
	fmt.Fprintln(pinW, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_buffers"}}`)
	pinned := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(pinOutR)
		sc.Scan()
		pinned <- sc.Text()
		d2.msgs <- struct{}{}
	}()
	var line string
	d2.until("the pinned answer", func() bool {
		select {
		case line = <-pinned:
			return true
		default:
			return false
		}
	})
	if !strings.Contains(line, filepath.Join(other, "notes.txt")) {
		t.Errorf("the pinned bridge reached the wrong hang: %s", line)
	}
	t.Setenv(MCPSocketEnv, "")

	// Without a hang, a call fails and says so.
	m1.Close()
	m2.Close()
	inR2, inW2 := io.Pipe()
	outR2, outW2 := io.Pipe()
	go func() { _ = ServeMCPBridge(context.Background(), inR2, outW2, sockets, agentDir); outW2.Close() }()
	defer inW2.Close()
	fmt.Fprintln(inW2, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_buffers"}}`)
	out2 := bufio.NewScanner(outR2)
	if !out2.Scan() || !strings.Contains(out2.Text(), "hang is not running") {
		t.Errorf("without a hang: %s", out2.Text())
	}
}

func TestMCPOption(t *testing.T) {
	sock := mcpSocket(t)
	m, err := Open(nil, Options{MCPSocket: sock})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 40, 8)
	exists := func() bool { _, err := os.Stat(sock); return err == nil }
	if !exists() {
		t.Fatal("not listening by default")
	}
	d.press(": " + keysOfText("set mcp false") + " enter")
	if exists() || m.mcp != nil {
		t.Error("still listening after :set mcp false")
	}
	d.press(": " + keysOfText("set mcp true") + " enter")
	if !exists() {
		t.Fatal("not listening again")
	}
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if r := bufio.NewScanner(conn); !r.Scan() || !strings.Contains(r.Text(), `"result":{}`) {
		t.Errorf("ping: %q", r.Text())
	}
}
