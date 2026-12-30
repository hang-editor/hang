// Package mcp is a Model Context Protocol server: it offers tools to an
// agent over newline-delimited JSON-RPC 2.0, as MCP's stdio transport
// does. hang uses it to let agents read its buffers, selections and
// diagnostics.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
)

// ProtocolVersion is the newest MCP version the server speaks; it
// answers a client asking for an older one it knows with that one.
const ProtocolVersion = "2025-06-18"

var versions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// Tool is a tool the server offers.
type Tool struct {
	Name        string
	Description string
	// InputSchema is the JSON schema of its arguments, an object.
	InputSchema map[string]any
	// Call runs it with the arguments the agent sent. An error is a
	// failed call the agent is told about, not a protocol error.
	Call func(ctx context.Context, args json.RawMessage) (string, error)
}

// Info names the server to the client.
type Info struct {
	Name, Version string
	// Instructions, when set, tell the agent how to use the tools.
	Instructions string
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// The JSON-RPC error codes the server answers with.
const (
	parseError     = -32700
	invalidRequest = -32600
	methodNotFound = -32601
	invalidParams  = -32602
)

// Serve answers requests read from r on w until r ends or ctx is done.
// Tool calls run concurrently; their answers are written as they come.
func Serve(ctx context.Context, r io.Reader, w io.Writer, info Info, tools []Tool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex // guards w
	write := func(m message) {
		m.JSONRPC = "2.0"
		data, err := json.Marshal(m)
		if err != nil {
			data, _ = json.Marshal(message{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{-32603, err.Error()}})
		}
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write(append(data, '\n'))
	}
	var calls sync.WaitGroup
	defer calls.Wait()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var m message
		if err := json.Unmarshal(line, &m); err != nil {
			write(message{ID: json.RawMessage("null"), Error: &rpcError{parseError, "not JSON: " + err.Error()}})
			continue
		}
		if m.Method == "" {
			continue // a response; the server sends no requests
		}
		if len(m.ID) == 0 {
			continue // a notification, such as notifications/initialized
		}
		reply := func(result any, err *rpcError) { write(message{ID: m.ID, Result: result, Error: err}) }
		switch m.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(m.Params, &p)
			version := ProtocolVersion
			if slices.Contains(versions, p.ProtocolVersion) {
				version = p.ProtocolVersion
			}
			result := map[string]any{
				"protocolVersion": version,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": info.Name, "version": info.Version},
			}
			if info.Instructions != "" {
				result["instructions"] = info.Instructions
			}
			reply(result, nil)
		case "ping":
			reply(map[string]any{}, nil)
		case "tools/list":
			list := make([]map[string]any, len(tools))
			for i, t := range tools {
				schema := t.InputSchema
				if schema == nil {
					schema = map[string]any{"type": "object"}
				}
				list[i] = map[string]any{"name": t.Name, "description": t.Description, "inputSchema": schema}
			}
			reply(map[string]any{"tools": list}, nil)
		case "tools/call":
			var p struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if err := json.Unmarshal(m.Params, &p); err != nil {
				reply(nil, &rpcError{invalidParams, err.Error()})
				continue
			}
			i := slices.IndexFunc(tools, func(t Tool) bool { return t.Name == p.Name })
			if i < 0 {
				reply(nil, &rpcError{invalidParams, fmt.Sprintf("there is no tool %q", p.Name)})
				continue
			}
			if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
				p.Arguments = json.RawMessage("{}")
			}
			calls.Add(1)
			go func(t Tool, args json.RawMessage) {
				defer calls.Done()
				text, err := t.Call(ctx, args)
				result := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
				if err != nil {
					result["content"] = []map[string]any{{"type": "text", "text": err.Error()}}
					result["isError"] = true
				}
				reply(result, nil)
			}(tools[i], p.Arguments)
		default:
			reply(nil, &rpcError{methodNotFound, "hang does not offer " + m.Method})
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// Args decodes a tool's arguments, for Call functions.
func Args[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("the arguments do not fit: %w", err)
	}
	return v, nil
}
