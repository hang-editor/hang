package app

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
)

// signInTimeout is how long :copilot-sign-in waits for the user to finish
// at GitHub.
const signInTimeout = 15 * time.Minute

type (
	copilotSignIn struct {
		client *hlsp.Client
		res    hlsp.SignInResult
		err    error
	}
	copilotDone struct {
		what string // "sign-in" or "sign-out"
		err  error
		// canceled is set when the user did not go on to GitHub.
		canceled bool
	}
)

// copilot returns a running GitHub Copilot server, or nil.
func (m *Model) copilot() *server {
	for _, srv := range m.servers {
		if srv.client != nil && hlsp.IsCopilot(srv.cfg) {
			return srv
		}
	}
	return nil
}

// copilotSignIn is :copilot-sign-in: Copilot's server gives a code, which
// is copied to the clipboard and shown with a choice to go on; going on
// opens GitHub in the browser, where the code is entered, and waits until
// that is done.
func (m *Model) copilotSignIn() tea.Cmd {
	srv := m.copilot()
	if srv == nil {
		m.fail("no Copilot server is running: add hang.copilot() to the config and open a file")
		return nil
	}
	c := srv.client
	m.message = "Asking Copilot to sign in…"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		res, err := c.SignIn(ctx)
		return copilotSignIn{c, res, err}
	}
}

func (m *Model) copilotSignedIn(msg copilotSignIn) tea.Cmd {
	switch {
	case msg.err != nil:
		m.fail("Copilot sign-in: " + oneLine(msg.err.Error()))
		m.hover = "Copilot sign-in failed:\n" + msg.err.Error()
		m.logTo(m.serverOf(msg.client), "sign-in failed: "+msg.err.Error())
		return nil
	case msg.res.UserCode == "" || msg.res.Command == nil:
		who := msg.res.User
		if who == "" {
			who = msg.res.Status
		}
		m.message = "Copilot: signed in " + who
		return nil
	}
	code := msg.res.UserCode
	copied := ""
	if m.shared.Clipboard != nil && m.shared.Clipboard.Write(false, code) == nil {
		copied = " (copied)"
	}
	reply := make(chan int, 1)
	m.ask(hlsp.Ask{Client: msg.client, Type: lsp.Info, Reply: reply,
		Text:    "enter the code " + code + copied + " at GitHub to sign in",
		Actions: []string{"Open GitHub to enter " + code, "Cancel"}})
	c, cmd := msg.client, *msg.res.Command
	return func() tea.Msg {
		if <-reply != 0 {
			return copilotDone{what: "sign-in", canceled: true}
		}
		ctx, cancel := context.WithTimeout(context.Background(), signInTimeout)
		defer cancel()
		return copilotDone{what: "sign-in", err: c.Execute(ctx, cmd)}
	}
}

// copilotSignOut is :copilot-sign-out.
func (m *Model) copilotSignOut() tea.Cmd {
	srv := m.copilot()
	if srv == nil {
		m.fail("no Copilot server is running")
		return nil
	}
	c := srv.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		return copilotDone{what: "sign-out", err: c.SignOut(ctx)}
	}
}

func (m *Model) copilotDone(msg copilotDone) {
	switch {
	case msg.canceled:
		m.message = "Copilot sign-in canceled"
	case msg.err != nil:
		// Copilot's errors run long; the popup shows them whole.
		m.fail("Copilot " + msg.what + ": " + oneLine(msg.err.Error()))
		m.hover = "Copilot " + msg.what + " failed:\n" + msg.err.Error()
	case msg.what == "sign-in":
		m.message = "Signed in to Copilot"
	default:
		m.message = "Signed out of Copilot"
	}
}

// copilotStatus keeps what Copilot's server says of itself, and shows
// problems in the status line; not being signed in points to
// :copilot-sign-in.
func (m *Model) copilotStatus(st hlsp.Status) {
	srv := m.serverOf(st.Client)
	if srv == nil {
		return
	}
	srv.status = st
	text := st.Message
	m.logTo(srv, "status "+st.Kind+": "+text)
	if text == "" {
		return
	}
	switch st.Kind {
	case "Error":
		m.fail(srv.cfg.Name + ": " + oneLine(text) + " (:copilot-sign-in)")
	case "Warning":
		m.message = srv.cfg.Name + ": " + oneLine(text)
	}
}

// syncFocus tells Copilot's servers which of their documents is shown,
// when that changed.
func (m *Model) syncFocus() {
	for _, srv := range m.servers {
		if srv.client == nil || !hlsp.IsCopilot(srv.cfg) {
			continue
		}
		uri := ""
		for _, d := range m.b.docs {
			if d.srv == srv && d.open {
				uri = d.uri
			}
		}
		if srv.told && srv.focused == uri {
			continue
		}
		srv.focused, srv.told = uri, true
		srv.client.DidFocus(uri)
	}
}
