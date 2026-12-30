package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/editor"
)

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

// lensLaunch is what hang.Debug debugs.
type lensLaunch struct {
	// launch are launch arguments put over the debugger's own, or in
	// their place when replace is set; program fills their {file}; dir,
	// when set, is where the adapter runs.
	launch       map[string]any
	replace      bool
	program, dir string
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
