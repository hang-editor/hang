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

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/editor"
)

// lensDebuggers are the lens and code action commands that debug, by
// name: hang carries them out with its own debugger of a kind of file
// instead of asking the server, as rust-analyzer's VS Code extension and
// zirric's do.
var lensDebuggers = map[string]lensDebugger{
	"rust-analyzer.debugSingle": {file: "main.rs", prepare: prepareCargo},
	"zirric.debugTest":          {file: "lens.zirr", prepare: prepareZirricTest},
}

// lensDebugger is how hang carries out a command that debugs: with the
// debugger of file's kind, or of the name debugger, launched as prepare
// reads the arguments.
type lensDebugger struct {
	file, debugger string
	prepare        func(args []json.RawMessage) (lensLaunch, error)
}

// configCommand carries out a server's command with the config's
// hang.ClientCommand, which gets the command's arguments.
func (m *Model) configCommand(cc *config.ClientCommand, raw []json.RawMessage) tea.Cmd {
	args := make(config.Arguments, len(raw))
	for i, r := range raw {
		if err := json.Unmarshal(r, &args[i]); err != nil {
			m.fail(fmt.Sprintf("%s: argument %d: %s", cc.Command, i+1, err))
			return nil
		}
	}
	return m.callPluginWith(editor.CallPlugin{Plugin: cc.Run, Ctx: editor.Ctx{Count: 1}}, args)
}

// debugEffect carries out hang.Debug: the debugger of its name, or the
// shown file's, launched with its arguments in place of the debugger's
// own; their "cwd" is also where the debugger runs, and {file} the
// shown file.
func (m *Model) debugEffect(e config.Debug) (tea.Cmd, error) {
	if m.debug != nil || m.debugStarting != nil {
		return nil, errors.New("a debug session is running; :debug-stop ends it")
	}
	var d Debugger
	var ok bool
	if e.Debugger != "" {
		if d, ok = m.debuggerNamed(e.Debugger); !ok {
			return nil, errors.New("there is no debugger " + e.Debugger)
		}
	} else if d, ok = m.debuggerFor(m.b.path); !ok {
		return nil, errors.New("no debugger for " + filepath.Base(m.b.path))
	}
	if d, ok = d.installed(); !ok {
		return nil, errors.New(d.Command[0] + " is not installed")
	}
	dir, _ := e.Launch["cwd"].(string)
	return m.launchLens(d, lensLaunch{launch: e.Launch, replace: true, dir: dir, program: m.b.path}), nil
}

// lensLaunch is what a debugging command debugs.
type lensLaunch struct {
	// launch are launch arguments put over the debugger's own, or in
	// their place when replace is set; program fills their {file}; dir,
	// when set, is where the adapter runs.
	launch       map[string]any
	replace      bool
	program, dir string
	// build, when set, makes the program first, off the update loop,
	// as cargo builds a test: it returns the launch in place of this
	// one. doing says what it does meanwhile.
	build func(ctx context.Context) (lensLaunch, error)
	doing string
}

// lensBuilt is the answer of a debugging command's build.
type lensBuilt struct {
	d      Debugger
	launch lensLaunch
	err    error
}

// debugLens carries out a command that debugs.
func (m *Model) debugLens(name string, ld lensDebugger, args []json.RawMessage) tea.Cmd {
	if m.debug != nil || m.debugStarting != nil {
		m.fail("a debug session is running; :debug-stop ends it")
		return nil
	}
	ll, err := ld.prepare(args)
	if err != nil {
		m.fail(name + ": " + err.Error())
		return nil
	}
	var d Debugger
	var ok bool
	if ld.debugger != "" {
		if d, ok = m.debuggerNamed(ld.debugger); !ok {
			m.fail(name + ": there is no debugger " + ld.debugger)
			return nil
		}
		if d, ok = d.installed(); !ok {
			m.fail(d.Command[0] + " is not installed; it carries out " + name)
			return nil
		}
	} else {
		ext := filepath.Ext(ld.file)
		if d, ok = m.debuggerFor(ld.file); !ok {
			m.fail("no debugger for " + ext + " files")
			return nil
		}
		if d, ok = d.installed(); !ok {
			m.fail(d.Command[0] + " is not installed; it debugs " + ext + " files")
			return nil
		}
	}
	if ll.build == nil {
		return m.launchLens(d, ll)
	}
	m.message = ll.doing
	ctx, cancel := context.WithTimeout(context.Background(), debugLaunchWait)
	return func() tea.Msg {
		defer cancel()
		built, err := ll.build(ctx)
		return lensBuilt{d, built, err}
	}
}

func (m *Model) lensBuiltShown(msg lensBuilt) tea.Cmd {
	if msg.err != nil {
		m.fail(msg.err.Error())
		return nil
	}
	if m.debug != nil || m.debugStarting != nil {
		m.fail("a debug session started while building; :debug-stop ends it")
		return nil
	}
	return m.launchLens(msg.d, msg.launch)
}

// launchLens launches d as a debugging command asks.
func (m *Model) launchLens(d Debugger, ll lensLaunch) tea.Cmd {
	launch := map[string]any{}
	if !ll.replace {
		for k, v := range d.Launch {
			launch[k] = v
		}
	}
	for k, v := range ll.launch {
		launch[k] = v
	}
	d.Launch = launch
	if ll.dir != "" {
		d.Dir = ll.dir
	}
	return m.launchDebug(d, ll.program)
}

// prepareZirricTest reads zirric.debugTest's argument, {test, cwd}: the
// test's full name, or a test module's, run in the project's folder.
func prepareZirricTest(args []json.RawMessage) (lensLaunch, error) {
	var a struct {
		Test string `json:"test"`
		Cwd  string `json:"cwd"`
	}
	if len(args) == 0 || json.Unmarshal(args[0], &a) != nil || a.Test == "" {
		return lensLaunch{}, errors.New("no test to debug")
	}
	launch := map[string]any{"test": a.Test}
	if a.Cwd != "" {
		launch["cwd"] = a.Cwd
	}
	return lensLaunch{launch: launch, replace: true, dir: a.Cwd}, nil
}

// prepareCargo reads rust-analyzer's debugSingle: it builds the
// runnable's test or program with cargo (--no-run, so nothing runs yet)
// and debugs what it built, with the runnable's arguments, folder and
// environment.
func prepareCargo(args []json.RawMessage) (lensLaunch, error) {
	var r runnable
	if len(args) == 0 || json.Unmarshal(args[0], &r) != nil {
		return lensLaunch{}, errors.New("no runnable")
	}
	if r.Kind == "shell" {
		return lensLaunch{}, errors.New("hang debugs cargo runnables only")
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
	build := func(ctx context.Context) (lensLaunch, error) {
		cmd := exec.CommandContext(ctx, cargo, cargoArgs...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return lensLaunch{}, fmt.Errorf("cargo failed: %s", lastLine(stderr.String(), err))
		}
		program, err := cargoExecutable(out)
		if err != nil {
			return lensLaunch{}, err
		}
		launch := map[string]any{"args": toAny(r.Args.ExecutableArgs)}
		if dir != "" {
			launch["cwd"] = dir
		}
		if len(env) > 0 {
			launch["env"] = toAny(env)
		}
		return lensLaunch{launch: launch, program: program}, nil
	}
	return lensLaunch{build: build, doing: "building " + r.Label + " for the debugger…"}, nil
}

// toAny makes strings a JSON array of a launch request.
func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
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
