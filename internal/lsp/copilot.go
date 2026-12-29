package lsp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
)

// Status is GitHub Copilot's didChangeStatus: Kind is "Normal", "Error"
// (not signed in or not allowed), "Warning" (a passing problem) or
// "Inactive" (the file is left out); Command is something to offer the
// user, such as signing in.
type Status struct {
	Client  *Client
	Kind    string   `json:"kind"`
	Message string   `json:"message"`
	Busy    bool     `json:"busy"`
	Command *Command `json:"command"`
}

// SignInResult is the answer to Copilot's signIn: a code for the user to
// enter at GitHub and the command that finishes signing in, or, when
// signed in already, Status and User.
type SignInResult struct {
	UserCode        string   `json:"userCode"`
	VerificationURI string   `json:"verificationUri"`
	Command         *Command `json:"command"`
	Status          string   `json:"status"`
	User            string   `json:"user"`
}

// IsCopilot reports whether a server is GitHub Copilot's: its program, or
// a server named copilot.
func IsCopilot(c ServerConfig) bool {
	return c.Name == "copilot" || len(c.Command) > 0 &&
		strings.TrimSuffix(filepath.Base(c.Command[0]), ".exe") == "copilot-language-server"
}

// SignIn starts signing in to Copilot (its signIn request).
func (c *Client) SignIn(ctx context.Context) (SignInResult, error) {
	var r SignInResult
	err := c.Call(ctx, "signIn", map[string]any{}, &r)
	return r, err
}

// SignOut signs out of Copilot (its signOut request).
func (c *Client) SignOut(ctx context.Context) error {
	var raw json.RawMessage
	return c.Call(ctx, "signOut", map[string]any{}, &raw)
}

// DidFocus tells Copilot's server which document is shown (its
// textDocument/didFocus), or that none of its documents is, with "".
func (c *Client) DidFocus(uri string) {
	params := map[string]any{}
	if uri != "" {
		params["textDocument"] = map[string]any{"uri": uri}
	}
	c.notify("textDocument/didFocus", params)
}
