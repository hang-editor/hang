package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// cargoBuilt is the answer of building a runnable for the debugger.
type cargoBuilt struct {
	d       Debugger
	program string
	args    []string
	dir     string
	env     []string
	err     error
}

// debugRunnable is rust-analyzer's debugSingle: it builds the runnable's
// test or program with cargo (--no-run, so nothing runs yet) and debugs
// what it built with the debugger of Rust files, as rust-analyzer's VS
// Code extension does.
func (m *Model) debugRunnable(args []json.RawMessage) tea.Cmd {
	var r runnable
	if len(args) == 0 || json.Unmarshal(args[0], &r) != nil {
		m.fail("rust-analyzer.debugSingle: no runnable")
		return nil
	}
	if r.Kind == "shell" {
		m.fail("rust-analyzer.debugSingle: hang debugs cargo runnables only")
		return nil
	}
	if m.debug != nil || m.debugStarting != nil {
		m.fail("a debug session is running; :debug-stop ends it")
		return nil
	}
	d, ok := m.debuggerFor("main.rs")
	if !ok {
		m.fail("no debugger for .rs files")
		return nil
	}
	if _, err := exec.LookPath(d.Command[0]); err != nil {
		m.fail(d.Command[0] + " is not installed; it debugs Rust programs")
		return nil
	}
	cargo := r.Args.OverrideCargo
	if cargo == "" {
		cargo = "cargo"
	}
	cargoArgs := slices.Clone(r.Args.CargoArgs)
	if len(cargoArgs) > 0 && cargoArgs[0] == "run" {
		cargoArgs[0] = "build" // cargo run has no --no-run
	} else {
		cargoArgs = append(cargoArgs, "--no-run")
	}
	cargoArgs = append(append(cargoArgs, "--message-format=json"), r.Args.CargoExtraArgs...)
	dir := r.Args.Cwd
	if dir == "" {
		dir = r.Args.WorkspaceRoot
	}
	var env []string
	for k, v := range r.Args.Environment {
		env = append(env, k+"="+v)
	}
	slices.Sort(env)
	m.message = "building " + r.Label + " for the debugger…"
	ctx, cancel := context.WithTimeout(context.Background(), debugLaunchWait)
	return func() tea.Msg {
		defer cancel()
		cmd := exec.CommandContext(ctx, cargo, cargoArgs...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		built := cargoBuilt{d: d, args: r.Args.ExecutableArgs, dir: dir, env: env}
		if err != nil {
			built.err = fmt.Errorf("cargo failed: %s", lastLine(stderr.String(), err))
			return built
		}
		built.program, built.err = cargoExecutable(out)
		return built
	}
}

// cargoExecutable finds the one executable cargo built in its JSON
// messages.
func cargoExecutable(out []byte) (string, error) {
	var found []string
	s := bufio.NewScanner(bytes.NewReader(out))
	s.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for s.Scan() {
		var msg struct {
			Reason     string  `json:"reason"`
			Executable *string `json:"executable"`
		}
		if json.Unmarshal(s.Bytes(), &msg) == nil && msg.Reason == "compiler-artifact" && msg.Executable != nil && *msg.Executable != "" {
			found = append(found, *msg.Executable)
		}
	}
	switch len(found) {
	case 0:
		return "", errors.New("cargo built no program to debug")
	case 1:
		return found[0], nil
	}
	names := make([]string, len(found))
	for i, f := range found {
		names[i] = filepath.Base(f)
	}
	return "", fmt.Errorf("cargo built %d programs (%s); debug one with :debug-start path/to/program", len(found), strings.Join(names, ", "))
}

// lastLine is the last line of what a failing command printed, else its
// error.
func lastLine(s string, err error) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		return l
	}
	return err.Error()
}

// cargoBuiltShown launches the debugger on what cargo built.
func (m *Model) cargoBuiltShown(msg cargoBuilt) tea.Cmd {
	if msg.err != nil {
		m.fail(msg.err.Error())
		return nil
	}
	if m.debug != nil || m.debugStarting != nil {
		m.fail("a debug session started while building; :debug-stop ends it")
		return nil
	}
	d := msg.d
	launch := map[string]any{}
	for k, v := range d.Launch {
		launch[k] = v
	}
	args := make([]any, len(msg.args))
	for i, a := range msg.args {
		args[i] = a
	}
	launch["args"] = args
	if msg.dir != "" {
		launch["cwd"] = msg.dir
	}
	if len(msg.env) > 0 {
		env := make([]any, len(msg.env))
		for i, e := range msg.env {
			env[i] = e
		}
		launch["env"] = env
	}
	d.Launch = launch
	return m.launchDebug(d, msg.program)
}
