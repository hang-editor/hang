package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/text"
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
	sized(m, 60, 12)
	d.run(m.Init())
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
	if strings.Join(names, " ") != "list_buffers read_buffer get_selections get_diagnostics" {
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

	m.Close()
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Errorf("the socket is left after closing: %v", err)
	}
}
