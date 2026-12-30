package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Call connects to a server over rw, initializes and calls one tool,
// returning its text. A tool that fails returns its text as the error.
func Call(ctx context.Context, rw io.ReadWriter, name string, args json.RawMessage) (string, error) {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	type answer struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *rpcError       `json:"error"`
	}
	r := bufio.NewScanner(rw)
	r.Buffer(make([]byte, 64*1024), 64*1024*1024)
	read := func(id int) (json.RawMessage, error) {
		for r.Scan() {
			var a answer
			if err := json.Unmarshal(r.Bytes(), &a); err != nil || a.ID != id {
				continue // not the answer waited for
			}
			if a.Error != nil {
				return nil, errors.New(a.Error.Message)
			}
			return a.Result, nil
		}
		if err := r.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("the server hung up")
	}
	send := func(m map[string]any) error {
		m["jsonrpc"] = "2.0"
		data, err := json.Marshal(m)
		if err != nil {
			return err
		}
		_, err = rw.Write(append(data, '\n'))
		return err
	}
	done := make(chan struct{})
	defer close(done)
	if c, ok := rw.(io.Closer); ok {
		go func() {
			select {
			case <-ctx.Done():
				c.Close()
			case <-done:
			}
		}()
	}
	if err := send(map[string]any{"id": 1, "method": "initialize", "params": map[string]any{
		"protocolVersion": ProtocolVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "hang mcp", "version": "1"}}}); err != nil {
		return "", err
	}
	if _, err := read(1); err != nil {
		return "", err
	}
	if err := send(map[string]any{"method": "notifications/initialized"}); err != nil {
		return "", err
	}
	if err := send(map[string]any{"id": 2, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}); err != nil {
		return "", err
	}
	raw, err := read(2)
	if err != nil {
		return "", err
	}
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("the answer does not fit: %w", err)
	}
	var text strings.Builder
	for _, c := range result.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	if result.IsError {
		return "", errors.New(text.String())
	}
	return text.String(), nil
}
