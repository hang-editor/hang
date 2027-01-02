//go:build js

// Command hang-wasm is hang in the browser. web/hang-worker.js runs it in
// a web worker, with the project's files in memory (memfs.js), and the
// page draws its screen with xterm.js. Zirric's language server and
// debugger run in workers of their own, which internal/proc starts
// through the page.
//
// The worker sets the environment: HANG_PROJECT is the project folder,
// HANG_OPEN the file to open ("" opens the file picker), HANG_COLUMNS and
// HANG_ROWS the terminal's size. It calls the functions this program
// sets on globalThis.hang: input(bytes) for what the user types and
// resize(columns, rows). This program calls hangOutput(bytes) with what
// to draw, hangReady() once it runs and hangExited(code) when it quits.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall/js"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/hang-editor/hang/internal/app"
	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/lsp"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "hang:", err)
		js.Global().Call("hangExited", 1)
		return
	}
}

func run() error {
	if dir := os.Getenv("HANG_PROJECT"); dir != "" {
		if err := os.Chdir(dir); err != nil {
			return err
		}
	}
	args := []string{"."}
	if open := os.Getenv("HANG_OPEN"); open != "" {
		args = []string{open}
	}
	// Zirric's tools cannot fetch the hang API here, so a config lists
	// hang's own copy, written afresh each start.
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	apiDir := filepath.Join(home, ".local", "share", "hang", "api")
	if err := config.WriteAPI(apiDir); err != nil {
		return err
	}
	initConfig := func(dir string) error { return config.InitLocal(dir, apiDir) }
	configDir := config.Dir()
	if os.Getenv("HANG_OPEN_CONFIG") != "" {
		path, err := prepareConfig(configDir, os.Getenv("HANG_CONFIG_TEXT"), initConfig)
		if err != nil {
			return err
		}
		args = append([]string{path}, args...)
	}
	m, err := app.Open(args, app.Options{
		ConfigDir:    configDir,
		InitConfig:   initConfig,
		Clipboard:    &clipboard{},
		Shell:        noShell,
		OpenExternal: openExternal,
		Servers:      lsp.Defaults(),
		Debuggers:    app.DefaultDebuggers(),
	})
	if err != nil {
		return err
	}
	defer m.Close()

	in := newInput()
	p := tea.NewProgram(m,
		tea.WithInput(in),
		tea.WithOutput(output{}),
		tea.WithEnvironment(append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")),
		tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithWindowSize(envInt("HANG_COLUMNS", 80), envInt("HANG_ROWS", 24)),
		tea.WithoutSignalHandler(),
	)
	hang := js.ValueOf(map[string]any{
		"input": js.FuncOf(func(_ js.Value, args []js.Value) any {
			b := make([]byte, args[0].Get("length").Int())
			js.CopyBytesToGo(b, args[0])
			in.push(b)
			return nil
		}),
		"resize": js.FuncOf(func(_ js.Value, args []js.Value) any {
			w, h := args[0].Int(), args[1].Int()
			go p.Send(tea.WindowSizeMsg{Width: w, Height: h})
			return nil
		}),
	})
	js.Global().Set("hang", hang)
	js.Global().Call("hangReady")
	_, err = p.Run()
	if err != nil {
		return err
	}
	js.Global().Call("hangExited", m.ExitCode())
	return nil
}

// prepareConfig creates the config in dir if there is none, gives its
// config.zirr text when text is not empty, and returns config.zirr's
// path, for the page to open the config at start.
func prepareConfig(dir, text string, initConfig func(string) error) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "Cavefile")); errors.Is(err, os.ErrNotExist) {
		if err := initConfig(dir); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "config.zirr")
	if text != "" {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return "", err
		}
	}
	return path, nil
}

func envInt(name string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 {
		return n
	}
	return fallback
}

// output hands what hang draws to the page. Each line feed becomes a
// carriage return and a line feed, as a terminal's driver turns them
// (ONLCR), since the renderer leaves that to it.
type output struct{}

func (output) Write(b []byte) (int, error) {
	out := bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n"))
	arr := js.Global().Get("Uint8Array").New(len(out))
	js.CopyBytesToJS(arr, out)
	js.Global().Call("hangOutput", arr)
	return len(b), nil
}

// input is what the user types, in the order the page sends it.
type input struct {
	mu     sync.Mutex
	cond   *sync.Cond
	chunks [][]byte
}

func newInput() *input {
	in := &input{}
	in.cond = sync.NewCond(&in.mu)
	return in
}

func (in *input) push(b []byte) {
	in.mu.Lock()
	in.chunks = append(in.chunks, b)
	in.mu.Unlock()
	in.cond.Signal()
}

func (in *input) Read(p []byte) (int, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for len(in.chunks) == 0 {
		in.cond.Wait()
	}
	n := copy(p, in.chunks[0])
	if n == len(in.chunks[0]) {
		in.chunks = in.chunks[1:]
	} else {
		in.chunks[0] = in.chunks[0][n:]
	}
	return n, nil
}

// clipboard is the browser's clipboard, as far as the page may use it:
// it copies to it, and pastes from it when the browser lets the page
// read it, else what was copied last in hang.
type clipboard struct {
	mu   sync.Mutex
	text string
}

func (c *clipboard) Read(primary bool) (string, error) {
	if !primary {
		if text, ok := pageClipboard(); ok {
			c.mu.Lock()
			c.text = text
			c.mu.Unlock()
			return text, nil
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text, nil
}

// pasteWait is how long a paste waits for the browser, which may ask the
// user first whether the page may read the clipboard.
const pasteWait = 10 * time.Second

// pageClipboard is the text on the browser's clipboard, or false when
// the page cannot read it: hangPaste gives a promise of the text, or of
// null. Waiting for it blocks only this goroutine: the worker's event
// loop runs on, and brings the answer.
func pageClipboard() (string, bool) {
	paste := js.Global().Get("hangPaste")
	if paste.Type() != js.TypeFunction {
		return "", false
	}
	answer := make(chan js.Value, 1)
	then := js.FuncOf(func(_ js.Value, args []js.Value) any {
		answer <- args[0]
		return nil
	})
	paste.Invoke().Call("then", then)
	select {
	case v := <-answer:
		then.Release()
		if v.Type() != js.TypeString {
			return "", false
		}
		return v.String(), true
	case <-time.After(pasteWait):
		// then stays, for the answer that may still come.
		return "", false
	}
}

func (c *clipboard) Write(primary bool, s string) error {
	c.mu.Lock()
	c.text = s
	c.mu.Unlock()
	if !primary {
		if f := js.Global().Get("hangCopy"); f.Type() == js.TypeFunction {
			f.Invoke(s)
		}
	}
	return nil
}

func noShell(ctx context.Context, cmd string, input *string) (string, error) {
	return "", errors.New("shell commands are not available in the browser")
}

func openExternal(uri string) error {
	if f := js.Global().Get("hangOpenURL"); f.Type() == js.TypeFunction {
		f.Invoke(uri)
		return nil
	}
	return errors.New("cannot open " + uri + " here")
}
