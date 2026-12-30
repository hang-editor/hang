package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

// client talks to a server over pipes, as an agent would.
type client struct {
	t    *testing.T
	in   *io.PipeWriter
	out  *bufio.Scanner
	done chan error
}

func start(t *testing.T, tools []Tool) *client {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	c := &client{t: t, in: inW, out: bufio.NewScanner(outR), done: make(chan error, 1)}
	go func() {
		c.done <- Serve(context.Background(), inR, outW, Info{Name: "hang", Version: "test", Instructions: "read buffers"}, tools)
		outW.Close()
	}()
	t.Cleanup(func() {
		inW.Close()
		if err := <-c.done; err != nil {
			t.Errorf("serve: %v", err)
		}
	})
	return c
}

func (c *client) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.in, line+"\n"); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) answer() map[string]any {
	c.t.Helper()
	if !c.out.Scan() {
		c.t.Fatal("no answer")
	}
	var m map[string]any
	if err := json.Unmarshal(c.out.Bytes(), &m); err != nil {
		c.t.Fatalf("%v: %s", err, c.out.Bytes())
	}
	return m
}

func TestServe(t *testing.T) {
	echo := Tool{
		Name: "echo", Description: "Says it back.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
		Call: func(_ context.Context, raw json.RawMessage) (string, error) {
			args, err := Args[struct{ Text string }](raw)
			if err != nil {
				return "", err
			}
			if args.Text == "" {
				return "", errors.New("nothing to say")
			}
			return args.Text, nil
		},
	}
	c := start(t, []Tool{echo})

	c.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"agent","version":"1"}}}`)
	init := c.answer()
	result := init["result"].(map[string]any)
	if result["protocolVersion"] != "2025-03-26" || result["instructions"] != "read buffers" {
		t.Errorf("initialize: %v", result)
	}
	if result["serverInfo"].(map[string]any)["name"] != "hang" {
		t.Errorf("serverInfo: %v", result["serverInfo"])
	}
	// A notification gets no answer; the next answer is the ping's.
	c.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	c.send(`{"jsonrpc":"2.0","id":"p","method":"ping"}`)
	if a := c.answer(); a["id"] != "p" || a["error"] != nil {
		t.Errorf("ping: %v", a)
	}

	c.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := c.answer()["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "echo" || tools[0].(map[string]any)["inputSchema"] == nil {
		t.Errorf("tools: %v", tools)
	}

	call := func(args string) map[string]any {
		c.send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":` + args + `}}`)
		return c.answer()["result"].(map[string]any)
	}
	if r := call(`{"text":"hi"}`); r["isError"] != nil || r["content"].([]any)[0].(map[string]any)["text"] != "hi" {
		t.Errorf("call: %v", r)
	}
	if r := call(`{}`); r["isError"] != true || !strings.Contains(r["content"].([]any)[0].(map[string]any)["text"].(string), "nothing to say") {
		t.Errorf("a failing call: %v", r)
	}

	c.send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope"}}`)
	if e := c.answer()["error"].(map[string]any); e["code"].(float64) != invalidParams {
		t.Errorf("unknown tool: %v", e)
	}
	c.send(`{"jsonrpc":"2.0","id":5,"method":"resources/list"}`)
	if e := c.answer()["error"].(map[string]any); e["code"].(float64) != methodNotFound {
		t.Errorf("unknown method: %v", e)
	}
	c.send(`not json`)
	if e := c.answer()["error"].(map[string]any); e["code"].(float64) != parseError {
		t.Errorf("not JSON: %v", e)
	}
}

func TestServeUnknownVersion(t *testing.T) {
	c := start(t, nil)
	c.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if v := c.answer()["result"].(map[string]any)["protocolVersion"]; v != ProtocolVersion {
		t.Errorf("version %v", v)
	}
}

func TestCall(t *testing.T) {
	tools := []Tool{
		{Name: "hello", Call: func(context.Context, json.RawMessage) (string, error) { return "hi there", nil }},
		{Name: "broken", Call: func(context.Context, json.RawMessage) (string, error) { return "", errors.New("it broke") }},
	}
	for _, tc := range []struct{ tool, text, err string }{
		{"hello", "hi there", ""}, {"broken", "", "it broke"}, {"nope", "", `there is no tool "nope"`},
	} {
		a, b := net.Pipe()
		go func() {
			_ = Serve(context.Background(), b, b, Info{Name: "s"}, tools)
			b.Close()
		}()
		text, err := Call(context.Background(), a, tc.tool, nil)
		a.Close()
		if text != tc.text || (err == nil) != (tc.err == "") || err != nil && err.Error() != tc.err {
			t.Errorf("%s: %q, %v", tc.tool, text, err)
		}
	}
}
