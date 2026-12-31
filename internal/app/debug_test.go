package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/go-git/go-billy/v5/memfs"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/dap"
	"github.com/hang-editor/hang/internal/dap/daptest"
	"github.com/hang-editor/hang/internal/editor"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/lsp/lsptest"
	"github.com/hang-editor/hang/internal/ui/picker"
)

func fakeDebugger() Debugger {
	return Debugger{Config: daptest.Config(), Files: []string{".prog"}, Launch: map[string]any{"program": "{file}"}}
}

func TestDebugSession(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\ne\n", "notes.txt": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	stopLine := func() int {
		if m.debug == nil || !m.debug.stopped {
			return -1
		}
		return m.debug.stopLine
	}

	// Without a session the controls say how to start one.
	d.press("space G c")
	if !strings.Contains(m.message, ":debug-start") {
		t.Errorf("continue without a session: %q", m.message)
	}
	// A breakpoint on the third line, then launch: it stops there.
	d.press("2 j space G b g g space G l")
	d.until("stopped", func() bool { return stopLine() == 2 })
	if l, _ := cursorLineCol(m); l != 2 {
		t.Errorf("the cursor is on line %d, not where it stopped", l)
	}
	rows := strings.Split(frame(m), "\n")
	if !strings.HasPrefix(rows[2], stopSign) {
		t.Errorf("no stop sign:\n%s", strings.Join(rows[:4], "\n"))
	}
	if !strings.Contains(m.message, "breakpoint") {
		t.Errorf("message %q", m.message)
	}
	// The program's output shows in a panel.
	d.until("output", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "running") {
				return true
			}
		}
		return false
	})
	// Stepping goes one line on.
	d.press("space G n")
	d.until("stepped", func() bool { return stopLine() == 3 })
	// A breakpoint set while debugging is sent: continue stops there.
	d.press("j space G b space G c")
	d.until("at the new breakpoint", func() bool { return stopLine() == 4 })
	// Continuing past the last breakpoint ends the program and session.
	d.press("space G c")
	d.until("ended", func() bool { return m.debug == nil })
	if !strings.Contains(m.message, "exited") {
		t.Errorf("at the end: %q", m.message)
	}
	if strings.Contains(frame(m), stopSign) {
		t.Error("the stop sign stays after the session")
	}
}

func TestDebugStartWithoutADebugger(t *testing.T) {
	dir := writeFiles(t, map[string]string{"notes.txt": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "notes.txt")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	cmdline(m, "debug-start")
	if !strings.Contains(m.message, "no debugger for notes.txt") {
		t.Errorf("message %q", m.message)
	}
	cmdline(m, "debug-stop")
	if !strings.Contains(m.message, "no debug session") {
		t.Errorf("stop without a session: %q", m.message)
	}
}

func TestDebugVariablesAndFrames(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 14)
	d.press("space G v")
	if !strings.Contains(m.message, "no debug session") {
		t.Errorf("variables without a session: %q", m.message)
	}
	d.press("2 j space G b space G l")
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 2 })

	// The variables of where it stopped, as a tree.
	d.press("space G v")
	d.until("variables", func() bool { return m.picker != nil && m.pickerKind == "debug_variables" })
	f := frame(m)
	for _, want := range []string{"Locals", "line: int = 3", "program: Program = {...}"} {
		if !strings.Contains(f, want) {
			t.Errorf("no %q in\n%s", want, f)
		}
	}
	// Opening the structured one fetches its children.
	d.press("down down enter")
	d.until("children", func() bool { return strings.Contains(frame(m), `name: string = "main.prog"`) })
	if m.picker == nil {
		t.Fatal("opening a variable closed the tree")
	}
	d.press("esc")

	// The caller's frame: its line is shown and its variables listed.
	d.press("space G f")
	d.until("frames", func() bool { return m.picker != nil && m.pickerKind == "debug_frames" })
	f = frame(m)
	if !strings.Contains(f, "▶ main  ") || !strings.Contains(f, "start  ") {
		t.Errorf("frames:\n%s", f)
	}
	d.press("down enter")
	if l, _ := cursorLineCol(m); l != 0 || !strings.Contains(m.message, "frame start") {
		t.Errorf("after choosing the caller: line %d, %q", l, m.message)
	}
	d.press("space G v")
	d.until("the caller's variables", func() bool {
		return m.picker != nil && m.pickerKind == "debug_variables" && strings.Contains(frame(m), "line: int = 1")
	})
	d.press("esc")

	// Running, there is nothing to inspect.
	d.press("space G c")
	d.until("ended", func() bool { return m.debug == nil })
}

func TestDebugEval(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nline\nc\nd\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 14)
	cmdline(m, "debug-eval x")
	if !strings.Contains(m.message, "no debug session") {
		t.Errorf("without a session: %q", m.message)
	}
	d.press("2 j space G b space G l")
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 2 })

	d.press(": " + keysOfText("debug-eval x+1") + " enter")
	d.until("evaluated", func() bool { return m.message == "x+1 = evaluated x+1" })
	// The selection, in the chosen frame.
	d.press("k x space G e")
	d.until("the selection", func() bool { return m.message == "line = 3" })
	d.press("space G f")
	d.until("frames", func() bool { return m.picker != nil && m.pickerKind == "debug_frames" })
	d.press("down enter")
	d.press("j x space G e")
	d.until("in the caller", func() bool { return m.message == "line = 1" })
	// Long results go to a pane; failures say so.
	d.press(": " + keysOfText("debug-eval lines") + " enter")
	d.until("the pane", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug eval]" && strings.Count(b.ed.Text().String(), "a line") == 3 {
				return true
			}
		}
		return false
	})
	d.press(": " + keysOfText("debug-eval bad") + " enter")
	d.until("the error", func() bool { return m.isError && strings.Contains(m.message, "cannot evaluate bad") })
	// An adapter that dies says how.
	d.press(": " + keysOfText("debug-eval crash") + " enter")
	d.until("the end", func() bool { return m.debug == nil })
	if want := "the debug adapter fake exited (exit status 4): fake adapter: segmentation fault"; !m.isError || !strings.Contains(m.message, want) {
		t.Errorf("message %q, want %q", m.message, want)
	}
}

func TestConditionalAndLoggingBreakpoints(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\ne\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	// Line 2 never stops, line 3 logs, line 4 stops.
	d.press("j : " + keysOfText("debug-condition false") + " enter")
	if !strings.Contains(m.message, "stops when false") {
		t.Errorf("message %q", m.message)
	}
	d.press("j : " + keysOfText("debug-log at {line}") + " enter")
	d.press("j space G b")
	rows := strings.Split(frame(m), "\n")
	if !strings.HasPrefix(rows[1], conditionalSign) || !strings.HasPrefix(rows[2], logSign) || !strings.HasPrefix(rows[3], breakpointSign) {
		t.Errorf("signs:\n%s", strings.Join(rows[:5], "\n"))
	}
	// The editor's key offers the condition to change.
	d.press("k k space G ctrl+c")
	if _, got, _ := m.b.ed.Prompt(); got != "debug-condition false" {
		t.Errorf("the prompt holds %q", got)
	}
	d.press("esc")
	d.press("space G l")
	d.until("stopped at the plain breakpoint", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 3 })
	d.until("the log", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "at 3") {
				return true
			}
		}
		return false
	})
	// Taking the condition away makes it stop again, in the session.
	d.press("g g j : " + keysOfText("debug-condition") + " enter")
	if !strings.Contains(m.message, "stops always") {
		t.Errorf("message %q", m.message)
	}
	if bp, _ := m.b.ed.BreakpointOn(1); bp.Condition != "" {
		t.Errorf("condition %q stayed", bp.Condition)
	}
	d.press("space G c")
	d.until("ended", func() bool { return m.debug == nil })
}

func TestDebugRestart(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\n", "notes.txt": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space G r")
	if !strings.Contains(m.message, "nothing was debugged") {
		t.Errorf("restart first: %q", m.message)
	}
	stoppedAt := func(line int) func() bool {
		return func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == line }
	}
	d.press("j space G b space G l")
	d.until("stopped", stoppedAt(1))
	d.press("space G n")
	d.until("stepped", stoppedAt(2))
	// Restarting runs it again from the start, in a new session.
	first := m.debug
	d.press("space G r")
	d.until("stopped again", func() bool { return m.debug != first && stoppedAt(1)() })
	if m.isError {
		t.Errorf("after restarting: %q", m.message)
	}
	// Once it ended, from another file, it debugs the same program.
	d.press("space G c")
	d.until("ended", func() bool { return m.debug == nil })
	cmdline(m, "open "+filepath.Join(dir, "notes.txt"))
	d.press("space G r")
	d.until("restarted", stoppedAt(1))
	if filepath.Base(m.b.path) != "main.prog" {
		t.Errorf("stopped in %s", m.b.path)
	}
}

func TestDebugThreads(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\ne\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 14)
	d.press("space G s")
	if !strings.Contains(m.message, "no debug session") {
		t.Errorf("without a session: %q", m.message)
	}
	d.press("j space G b space G l")
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 1 })
	d.press("space G s")
	d.until("threads", func() bool { return m.picker != nil && m.pickerKind == "debug_threads" })
	if f := frame(m); !strings.Contains(f, "▶ main  (1)") || !strings.Contains(f, "worker  (2)") {
		t.Errorf("threads:\n%s", f)
	}
	// The worker waits on the last line.
	d.press("down enter")
	d.until("the worker shown", func() bool { return strings.HasPrefix(m.message, "thread worker") })
	if l, _ := cursorLineCol(m); l != 4 || m.debug.thread != 2 {
		t.Errorf("line %d, thread %d; %q", l, m.debug.thread, m.message)
	}
	// Its stack is what :debug-frames lists now.
	d.press("space G f")
	d.until("frames", func() bool { return m.picker != nil && m.pickerKind == "debug_frames" })
	if f := frame(m); !strings.Contains(f, "work  ") || strings.Contains(f, "start  ") {
		t.Errorf("the worker's frames:\n%s", f)
	}
}

func TestDebuggerFromTheConfig(t *testing.T) {
	cfg := daptest.Config()
	t.Setenv(strings.SplitN(cfg.Env[0], "=", 2)[0], "1") // the config cannot set it
	dir := configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	const fake = hang.debugger("fake", [%q, %q], [".prog"], ["program": "{file}"])
	// Replaces the built-in one of its name.
	const dlv = hang.Debugger("dlv", ["dlv-that-is-not-there"], [".go"], [:], "-l 127.0.0.1:{}", false)
	return hang.apply(config, [fake, dlv])
}
`, cfg.Command[0], cfg.Command[1]))
	files := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\n", "main.go": "package main\n"})
	m, err := Open([]string{filepath.Join(files, "main.prog")}, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second, Debuggers: DefaultDebuggers()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("j space G b space G l")
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 1 })
	d.press("space G t")
	d.until("ended", func() bool { return m.debug == nil })

	cmdline(m, "open "+filepath.Join(files, "main.go"))
	d.press("space G l")
	if !strings.Contains(m.message, "dlv-that-is-not-there is not installed") {
		t.Errorf("the config's dlv was not used: %q", m.message)
	}
}

func TestBrokenDebuggerInTheConfig(t *testing.T) {
	dir := configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Debugger("tcp", ["x"], [".x"], [:], "--port", false)])
}
`)
	m := withPlugins(t, dir, "")
	if !m.isError || !strings.Contains(m.message, `debugger "tcp": portArg "--port" has no {} for the port`) {
		t.Errorf("message %q", m.message)
	}
}

func TestDebugExceptions(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nraise\nc\nraise\ne\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 80, 12)
	cmdline(m, "debug-exceptions")
	if !strings.Contains(m.message, "no debug session") {
		t.Errorf("without a session: %q", m.message)
	}
	// By default only uncaught ones stop it: it stops at the breakpoint.
	d.press("4 g g space G b space G l")
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine >= 0 })
	if m.debug.stopLine != 3 {
		t.Errorf("stopped on line %d, want the breakpoint's", m.debug.stopLine+1)
	}
	cmdline(m, "debug-exceptions")
	if m.message != "exceptions: raised (Raised Exceptions) off, uncaught (Uncaught Exceptions) on" {
		t.Errorf("listed %q", m.message)
	}
	d.press(": " + keysOfText("debug-exceptions nope") + " enter")
	if !m.isError || !strings.Contains(m.message, `no exception filter "nope"`) {
		t.Errorf("an unknown filter: %q", m.message)
	}
	// Chosen, it holds for the next session: it stops at the first raise.
	d.press(": " + keysOfText("debug-exceptions raised") + " enter")
	if m.message != "the program stops at exceptions: raised" {
		t.Errorf("chose %q", m.message)
	}
	d.press("space G r")
	d.until("stopped at the exception", func() bool {
		return m.debug != nil && m.debug.stopped && m.debug.stopLine == 1 && strings.Contains(m.message, "stopped (exception)")
	})
	if !strings.HasSuffix(m.message, "at line 2: RuntimeError: raised on line 2") {
		t.Errorf("what the exception is: %q", m.message)
	}
	// Changed in a session, it applies at once: none lets it run on.
	d.press(": " + keysOfText("debug-exceptions none") + " enter")
	d.press("space G c")
	d.until("at the breakpoint", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 3 })
}

func TestExceptionDetailWithoutExceptionInfo(t *testing.T) {
	c := &dap.Client{} // supports no exceptionInfo
	ctx := context.Background()
	for _, tc := range []struct {
		reason string
		body   dap.StoppedEvent
		want   string
	}{
		{"exception", dap.StoppedEvent{Text: "ValueError: bad", Description: "Paused on exception"}, "ValueError: bad"},
		{"exception", dap.StoppedEvent{Description: "Paused on exception"}, "Paused on exception"},
		{"breakpoint", dap.StoppedEvent{Text: "not an exception"}, ""},
	} {
		if got := exceptionDetail(ctx, c, 1, tc.reason, tc.body); got != tc.want {
			t.Errorf("%s %+v: %q, want %q", tc.reason, tc.body, got, tc.want)
		}
	}
}

func TestDebugWatches(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\ne\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 14)
	watches := func() string {
		for _, b := range m.bufs {
			if b.title == "[watches]" {
				return b.ed.Text().String()
			}
		}
		return ""
	}
	// Watched before the session: evaluated at the first stop.
	d.press(": " + keysOfText("debug-watch line") + " enter")
	if m.message != "watching line" {
		t.Errorf("message %q", m.message)
	}
	d.press("j space G b space G l")
	d.until("evaluated at the stop", func() bool { return watches() == "line = 2\n" })
	// Added while stopped: evaluated at once; a failure shows in place.
	d.press(": " + keysOfText("debug-watch bad") + " enter")
	d.until("both", func() bool { return strings.HasPrefix(watches(), "line = 2\nbad = (") })
	// Every stop evaluates them again.
	d.press("space G n")
	d.until("after the step", func() bool { return strings.HasPrefix(watches(), "line = 3\n") })
	// In the frame chosen: the caller is on the first line.
	d.press("space G f")
	d.until("frames", func() bool { return m.picker != nil && m.pickerKind == "debug_frames" })
	d.press("down enter")
	d.until("in the caller", func() bool { return strings.HasPrefix(watches(), "line = 1\n") })
	d.press(": " + keysOfText("debug-unwatch bad") + " enter")
	d.until("one left", func() bool { return watches() == "line = 1\n" })
	// Values evaluated at an earlier stop, arriving late, are dropped.
	m.Update(debugWatched{m.debug, m.debug.stops - 1, []string{"line = stale"}})
	if strings.Contains(watches(), "stale") {
		t.Error("late values from an earlier stop shown")
	}
	d.press(": " + keysOfText("debug-unwatch nope") + " enter")
	if !m.isError || m.message != "not watching nope" {
		t.Errorf("unwatching what is not watched: %q", m.message)
	}
}

func TestBreakpointHits(t *testing.T) {
	// Line 2 runs three times: goto jumps back twice.
	dir := writeFiles(t, map[string]string{"main.prog": "a\nloop\ngoto 2\nend\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("j : " + keysOfText("debug-hits >= 2") + " enter")
	if m.message != "the breakpoint stops at hit >= 2" {
		t.Errorf("message %q", m.message)
	}
	if !strings.HasPrefix(strings.Split(frame(m), "\n")[1], conditionalSign) {
		t.Errorf("no sign for a breakpoint with hits:\n%s", frame(m))
	}
	stops := 0
	d.press("space G l")
	for {
		d.until("stopped or ended", func() bool {
			return m.debugStarting == nil && (m.debug == nil || m.debug.stopped && m.debug.stopLine >= 0)
		})
		if m.debug == nil {
			break
		}
		stops++
		d.press("space G c")
		d.until("running", func() bool { return m.debug == nil || !m.debug.stopped })
	}
	if stops != 2 {
		t.Errorf("stopped %d times, want 2 (the 2nd and 3rd hits)", stops)
	}
	// Taking the hits away leaves a breakpoint that stops always.
	cmdline(m, "debug-hits")
	if bp, _ := m.b.ed.BreakpointOn(1); bp.Hits != "" || m.message != "the breakpoint stops always" {
		t.Errorf("%+v, %q", bp, m.message)
	}
	if got := breakpointSays(editor.Breakpoint{Log: "x={x}", Condition: "x > 1", Hits: "3"}); got != "the breakpoint logs x={x} when x > 1, at hit 3" {
		t.Errorf("says %q", got)
	}
}

func TestDebugRunInTerminal(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\n"})
	dbg := fakeDebugger()
	dbg.Launch = map[string]any{"program": "{file}", "stopOnEntry": true,
		"terminal": []any{"sh", "-c", `echo "in $(basename "$PWD"): $FAKE_DAP_VAR"; sleep 5`}}
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{dbg}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 70, 14)
	d.press("space G l")
	d.until("the program in a terminal", func() bool {
		return slices.ContainsFunc(m.windows(), func(w *window) bool { return w.b.term != nil })
	})
	want := "in " + filepath.Base(dir) + ": set by the adapter"
	d.until("its output", func() bool { return strings.Contains(frame(m), want) })
	// The adapter heard the process id.
	d.until("the answer", func() bool {
		return m.debug != nil && strings.Contains(m.debug.output.String(), "running in a terminal as process ")
	})
	// The stop shows the program's file in another window: the terminal
	// stays in sight.
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine >= 0 })
	terminals := 0
	for _, w := range m.windows() {
		if w.b.term != nil {
			terminals++
		}
	}
	if terminals != 1 || m.b.term != nil || !strings.HasSuffix(m.b.path, "main.prog") {
		t.Errorf("after the stop: %d terminal windows, focused on %q:\n%s", terminals, m.b.path, frame(m))
	}
	// Ending the session leaves the terminal to the user; quitting stops it.
	cmdline(m, "debug-stop")
	for _, b := range m.bufs {
		if b.term != nil && b.term.done {
			t.Error("the terminal ended with the session")
		}
	}
}

func TestDebugBreakpointsPicker(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.prog": "one\ntwo\nthree\n", "b.prog": "four\nfive\n"})
	m, err := Open([]string{filepath.Join(dir, "a.prog"), filepath.Join(dir, "b.prog")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 80, 14)
	d.press("space G B")
	if m.picker != nil || m.message != "no breakpoints in the open files; space G b sets one" {
		t.Fatalf("without breakpoints: %q", m.message)
	}
	if !strings.HasSuffix(m.b.path, "a.prog") {
		t.Fatalf("shown first: %s", m.b.path)
	}
	d.press("j space G b") // a.prog line 2
	d.press(": " + keysOfText("buffer-next") + " enter")
	d.press("j : " + keysOfText("debug-hits 2") + " enter") // b.prog line 2
	d.press("g g space G B")
	if m.picker == nil || m.pickerKind != "debug_breakpoints" {
		t.Fatal("no picker")
	}
	got := strings.Join(m.picker.Matches(), "\n")
	for _, want := range []string{"a.prog:2  two", "b.prog:2  five  (stops at hit 2)"} {
		if !strings.Contains(got, want) {
			t.Errorf("items:\n%s\nlack %q", got, want)
		}
	}
	d.press(keysOfText("two") + " enter")
	if line, _ := cursorLineCol(m); !strings.HasSuffix(m.b.path, "a.prog") || line != 1 {
		t.Errorf("at %s line %d", m.b.path, line)
	}
}

func TestDebugTest(t *testing.T) {
	src := "func TestOne\n  body\nfunc helper\n  x\n"
	dir := writeFiles(t, map[string]string{"main.prog": src})
	dbg := fakeDebugger()
	dbg.TestLaunch = map[string]any{"program": "{file}", "test": "{test}"}
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{dbg}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	helper := strings.Index(src, "func helper")
	m.b.ed.SetSymbols(m.b.ed.Version(), []editor.SymbolSpan{
		{Kind: "function", Name: "TestOne", From: 0, To: helper, NameEnd: 12},
		{Kind: "function", Name: "helper", From: helper, To: len(src), NameEnd: helper + 11},
	})
	debugText := func() string {
		for _, b := range m.bufs {
			if b.title == "[debug]" {
				return b.ed.Text().String()
			}
		}
		return ""
	}
	// Not in a test.
	d.press("j j space G T")
	if !m.isError || m.message != "no test around the cursor; :debug-test TestName names one" {
		t.Fatalf("outside a test: %q", m.message)
	}
	d.press("g g j space G T")
	d.until("the test launched", func() bool { return strings.Contains(debugText(), "testing TestOne") })
	d.until("ended", func() bool { return m.debug == nil && m.debugStarting == nil })
	// A name given; restarting debugs the same test.
	d.press(": " + keysOfText("debug-test TestTwo") + " enter")
	d.until("named", func() bool { return strings.Contains(debugText(), "testing TestTwo") })
	d.until("ended", func() bool { return m.debug == nil && m.debugStarting == nil })
	if m.lastDebug == nil || m.lastDebug.d.Launch["test"] != "TestTwo" {
		t.Errorf("restart would launch %+v", m.lastDebug)
	}
	// A debugger that cannot run single tests says so.
	m.opts.Debuggers = []Debugger{fakeDebugger()}
	cmdline(m, "debug-test TestOne")
	if !m.isError || m.message != "fake cannot run a single test" {
		t.Errorf("without TestLaunch: %q", m.message)
	}
}

func TestDebugTestsFromTheConfig(t *testing.T) {
	cfg := daptest.Config()
	t.Setenv(strings.SplitN(cfg.Env[0], "=", 2)[0], "1")
	dir := configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	const fake = hang.debugger("fake", [%q, %q], [".prog"], ["program": "{file}"])
	return hang.apply(config, [fake, hang.DebugTests("fake", ["program": "{file}", "test": "{test}"])])
}
`, cfg.Command[0], cfg.Command[1]))
	files := writeFiles(t, map[string]string{"main.prog": "a\nb\n"})
	m, err := Open([]string{filepath.Join(files, "main.prog")}, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press(": " + keysOfText("debug-test TestThree") + " enter")
	d.until("the test launched", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "testing TestThree") {
				return true
			}
		}
		return false
	})
}

func TestBrokenDebugTestsInTheConfig(t *testing.T) {
	dir := configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.DebugTests("", [:])])
}
`)
	m := withPlugins(t, dir, "")
	if !m.isError || !strings.Contains(m.message, "DebugTests needs a debugger's name") {
		t.Errorf("message %q", m.message)
	}
}

func TestDebuggerInstallCheck(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\n"})
	missing := fakeDebugger()
	missing.Name, missing.Check, missing.Missing = "pkg", []string{"sh", "-c", "exit 1"}, "install pkg"
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{missing}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 70, 12)
	d.press("space G l")
	d.until("the check failed", func() bool { return m.debugStarting == nil && m.isError })
	if m.message != "debug: pkg is not installed (install pkg)" || m.debug != nil {
		t.Errorf("message %q", m.message)
	}
	// A check that passes starts the debugger.
	m.opts.Debuggers[0].Check = []string{"sh", "-c", "exit 0"}
	d.press("space G l")
	d.until("started", func() bool {
		return m.debugStarting == nil && !m.isError && strings.HasPrefix(m.message, "debugging with") || m.debug != nil
	})
}

func TestDefaultDebuggersServeEachKindOnce(t *testing.T) {
	seen := map[string]string{}
	for _, d := range DefaultDebuggers() {
		for _, f := range d.Files {
			if o, ok := seen[f]; ok {
				t.Errorf("%s debugged by %s and %s", f, o, d.Name)
			}
			seen[f] = d.Name
		}
	}
	if seen[".py"] != "debugpy" {
		t.Errorf(".py: %q", seen[".py"])
	}
}

func TestUnverifiedBreakpoints(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\n\nc\n\ne\n# note\ng\n"})
	dbg := fakeDebugger()
	dbg.Launch = map[string]any{"program": "{file}", "stopOnEntry": true}
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{dbg}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 70, 30)
	// One set before the session, on an empty line.
	d.press("j space G b space G l")
	d.until("started", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine >= 0 })
	debugText := func() string {
		for _, b := range m.bufs {
			if b.title == "[debug]" {
				return b.ed.Text().String()
			}
		}
		return ""
	}
	d.until("the note", func() bool {
		return strings.Contains(debugText(), "[hang] the breakpoint at line 2 is not set: no code on this line")
	})
	rows := strings.Split(frame(m), "\n")
	if !strings.HasPrefix(rows[1], unverifiedSign) {
		t.Errorf("no %s on line 2:\n%s", unverifiedSign, frame(m))
	}
	// One set while debugging, on code, and one on another empty line.
	d.press("j j space G b") // the stop put the cursor on line 1
	d.until("answered", func() bool { return len(m.debug.ids) == 2 })
	d.press("j space G b")
	d.until("the new one", func() bool { return strings.Contains(m.message, "line 4 is not set") })
	rows = strings.Split(frame(m), "\n")
	if !strings.HasPrefix(rows[2], breakpointSign) || !strings.HasPrefix(rows[3], unverifiedSign) {
		t.Errorf("signs:\n%s", frame(m))
	}
	// One the adapter moves to another line: the program will not stop on
	// this one.
	d.press("j j space G b")
	d.until("moved", func() bool { return strings.Contains(m.message, "the breakpoint at line 6 stops at line 7 instead") })
	if !m.isUnverified(m.b, 5) {
		t.Error("the moved breakpoint has no mark")
	}
	// The adapter verifying one later clears its mark.
	s := m.debug
	var id int
	for i, at := range s.ids {
		if at.line == 3 {
			id = i
		}
	}
	event := func(verified bool) tea.Cmd {
		body, _ := json.Marshal(dap.BreakpointEvent{Reason: "changed", Breakpoint: dap.Breakpoint{ID: id, Verified: verified}})
		return m.debugEventCmd(s, dap.Event{Name: "breakpoint", Body: body})
	}
	d.run(event(true))
	if m.isUnverified(m.b, 3) {
		t.Error("still unverified")
	}
	// Taken back for a moment, as lldb-dap does while loading the
	// program: not said. Taken back for good: said.
	m.message = ""
	due := time.Now().Add(debugNoteDelay)
	taken := event(false)
	d.run(event(true))
	d.run(taken)
	d.until("the moment", func() bool { return time.Now().After(due) })
	if strings.Contains(m.message, "not set") || m.isUnverified(m.b, 3) {
		t.Errorf("a moment's change was said: %q", m.message)
	}
	d.run(event(false))
	d.until("said", func() bool { return strings.Contains(m.message, "the breakpoint at line 4 is not set") })
	// Without a session, breakpoints are plain.
	d.press("space G t")
	d.until("ended", func() bool { return m.debug == nil })
	if rows = strings.Split(frame(m), "\n"); !strings.HasPrefix(rows[1], breakpointSign) {
		t.Errorf("after the session:\n%s", frame(m))
	}
}

func TestDebugAnswersAfterTheProgramWentOn(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("j space G b space G l")
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine >= 0 })
	s, earlier := m.debug, m.debug.stops-1
	const wentOn = "the program went on before the debugger answered; ask again when it stops"
	for _, late := range []tea.Msg{
		debugFrames{s: s, stop: earlier, frames: []dap.StackFrame{{ID: 1, Name: "old"}}},
		debugVariables{s: s, stop: earlier, items: []picker.Item{{Label: "old"}}},
		debugThreads{s: s, stop: earlier, threads: []dap.Thread{{ID: 1, Name: "old"}}},
	} {
		m.message = ""
		m.Update(late)
		if m.picker != nil || m.message != wentOn {
			t.Errorf("%T: picker %v, message %q", late, m.picker != nil, m.message)
		}
	}
	// Answers about this stop still show.
	m.Update(debugThreads{s: s, stop: s.stops, threads: []dap.Thread{{ID: 1, Name: "main"}}})
	if m.picker == nil {
		t.Error("a current answer was dropped")
	}
}

// A debugger whose program is not installed starts with its fallback.
func TestDebuggerFallback(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\n"})
	dbg := fakeDebugger()
	dbg.Fallback = dbg.Command
	dbg.Command = []string{"hang-test-no-such-adapter"}
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{dbg}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("j space G b space G l")
	d.until("stopped", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 1 })

	// Without either, it says the debugger's own program is missing.
	m2, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{{Config: dap.Config{Name: "x", Command: []string{"hang-test-no-such-adapter"}},
		Files: []string{".prog"}, Fallback: []string{"hang-test-no-such-fallback"}}}})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	sized(m2, 60, 12)
	press(m2, "space G l")
	if !strings.Contains(m2.message, "hang-test-no-such-adapter is not installed") {
		t.Errorf("message %q", m2.message)
	}
}

// A debugger that takes long to start gets a message saying why it may.
func TestDebugSlowStart(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	starting := &startingDebug{cancel: func() {}}
	m.debugStarting = starting
	m.Update(debugSlow{starting: starting, name: "lldb-dap", devMode: "disabled"})
	if !strings.Contains(m.message, "Developer Mode is off") || !strings.Contains(m.message, ":debug-stop") {
		t.Errorf("Developer Mode off: %q", m.message)
	}
	m.Update(debugSlow{starting: starting, name: "dlv"})
	if !strings.Contains(m.message, "still starting dlv (a first build") {
		t.Errorf("elsewhere: %q", m.message)
	}
	// Once started (or stopped), a late message says nothing.
	m.debugStarting = nil
	m.message = "stopped at a breakpoint"
	m.Update(debugSlow{starting: starting, name: "dlv"})
	if m.message != "stopped at a breakpoint" {
		t.Errorf("late: %q", m.message)
	}
}

// An adapter that runs programs in child sessions, as js-debug does: the
// child's stops are where the keys act, and stopping ends both.
func TestDebugChildSession(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\n"})
		dbg := fakeDebugger()
		if tcp {
			dbg.Config = daptest.TCPConfig()
		}
		dbg.Launch = map[string]any{"program": "{file}", "child": true}
		m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{dbg}})
		if err != nil {
			t.Fatal(err)
		}
		d := drive(t, m)
		sized(m, 60, 12)
		due := time.Now().Add(debugNoteDelay) // the note is due after this
		d.press("j space G b space G l")
		d.until("the child stopped", func() bool {
			return m.debug != nil && m.debug.parent != nil && m.debug.stopped && m.debug.stopLine == 1
		})
		root := m.debug.root()
		// The parent's breakpoints are not set, the child's are: no note.
		d.until("the note's time", func() bool { return time.Now().After(due) })
		if strings.Contains(m.message, "not set") || strings.Contains(frame(m), "Unbound") {
			t.Errorf("tcp %v: noted the parent's provisional breakpoints: %q", tcp, m.message)
		}
		// A breakpoint set now reaches the child too: continue stops there.
		d.press("j j space G b space G c")
		d.until("at the new breakpoint", func() bool { return m.debug != nil && m.debug.stopped && m.debug.stopLine == 3 })
		// The child's program ends; the parent session goes on.
		d.press("space G c")
		d.until("the child ended", func() bool { return m.debug == root && len(root.children) == 0 })
		d.press("space G t")
		if m.debug != nil {
			t.Errorf("tcp %v: still debugging after :debug-stop", tcp)
		}
		m.Close()
	}
}

// zirricFake is the built-in zirric debugger's launch arguments with the
// fake adapter's command.
func zirricFake(t *testing.T) Debugger {
	for _, d := range DefaultDebuggers() {
		if d.Name == "zirric" {
			d.Config = daptest.Config()
			return d
		}
	}
	t.Fatal("no zirric debugger built in")
	return Debugger{}
}

func TestZirricDebugLens(t *testing.T) {
	dir := writeFiles(t, map[string]string{"calc/_t/calc_t.zirr": "mod proj.calc._t\n"})
	path := filepath.Join(dir, "calc/_t/calc_t.zirr")
	// No Cavefile in the config folder: hang uses its default config.
	m, err := Open([]string{path}, Options{Debuggers: []Debugger{zirricFake(t)}, ConfigDir: t.TempDir(), Config: config.Options{RegistryFS: memfs.New()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 80, 20)
	debugText := func() string {
		for _, b := range m.bufs {
			if b.title == "[debug]" {
				return b.ed.Text().String()
			}
		}
		return ""
	}

	// Without a test, nothing starts.
	d.run(m.executeCommand(nil, hlsp.Command{Command: "zirric.debugTest", Arguments: []json.RawMessage{json.RawMessage(`{}`)}}))
	if !strings.Contains(m.message, "zirric.debugTest: no test to debug") {
		t.Errorf("message %q", m.message)
	}

	// The lens's test module, run in the project's folder; hang carries
	// it out (a nil client would fail if it went to the server).
	arg, _ := json.Marshal(map[string]string{"test": "proj.calc._t", "cwd": dir})
	d.run(m.executeCommand(nil, hlsp.Command{Command: "zirric.debugTest", Arguments: []json.RawMessage{arg}}))
	d.until("the launch", func() bool { return strings.Contains(debugText(), "testing proj.calc._t cwd "+dir+"\n") })
	if m.lastDebug == nil || m.lastDebug.d.Dir != dir || m.lastDebug.d.Launch["program"] != nil {
		t.Errorf("debugged %+v", m.lastDebug)
	}
	d.until("the end", func() bool { return m.debug == nil && m.debugStarting == nil })

	// :debug-test sends the test's short name with its file.
	d.press(": " + keysOfText("debug-test testAdds") + " enter")
	d.until("the test", func() bool { return strings.Contains(debugText(), "testing testAdds file "+path+"\n") })
}

// A config carries out the debug lenses without mentioning them: hang
// starts every config from hang.builtins.
func TestConfigKeepsBuiltinClientCommands(t *testing.T) {
	dir := configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Options(["scrolloff": 3])])
}
`)
	m := withPlugins(t, dir, "")
	d := drive(t, m)
	d.run(m.executeCommand(nil, hlsp.Command{Command: "zirric.debugTest", Arguments: []json.RawMessage{json.RawMessage(`{}`)}}))
	if !strings.Contains(m.message, "zirric.debugTest: no test to debug") {
		t.Errorf("message %q", m.message)
	}
}

func TestClientCommandReplacesABuiltInOne(t *testing.T) {
	cfg := daptest.Config()
	t.Setenv(strings.SplitN(cfg.Env[0], "=", 2)[0], "1")
	// The config's command replaces the built-in one of its name.
	dir := configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	const fake = hang.debugger("fake", [%q, %q], [".prog"], ["program": "{file}"])
	const debugTest = hang.ClientCommand("zirric.debugTest", fn(ctx, args) { [hang.Debug("fake", ["test": "my." + args[0], "cwd": args[1]])] })
	return hang.apply(config, [fake, debugTest])
}
`, cfg.Command[0], cfg.Command[1]))
	files := writeFiles(t, map[string]string{"main.prog": "a\nb\n"})
	m, err := Open([]string{filepath.Join(files, "main.prog")}, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	sized(m, 80, 12)
	args := []json.RawMessage{json.RawMessage(`"testAdds"`), json.RawMessage(strconv.Quote(files))}
	d.run(m.executeCommand(nil, hlsp.Command{Command: "zirric.debugTest", Arguments: args}))
	d.until("the test launched", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "testing my.testAdds cwd "+files+"\n") {
				return true
			}
		}
		return false
	})
	if m.lastDebug.d.Dir != files {
		t.Errorf("ran in %q", m.lastDebug.d.Dir)
	}
}

func TestBrokenClientCommandInTheConfig(t *testing.T) {
	dir := configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.ClientCommand("", fn(ctx, args) { [] })])
}
`)
	m := withPlugins(t, dir, "")
	if !m.isError || !strings.Contains(m.message, `ClientCommand needs a command's name`) {
		t.Errorf("message %q", m.message)
	}
}

// A config's client command is announced to servers, which then offer
// its lens; choosing the lens debugs as the config says.
func TestClientCommandLens(t *testing.T) {
	cfg := daptest.Config()
	t.Setenv(strings.SplitN(cfg.Env[0], "=", 2)[0], "1")
	dir := configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	const fake = hang.debugger("fake", [%q, %q], [".prog"], ["program": "{file}"])
	return hang.apply(config, [fake, hang.ClientCommand("fake.debug", fn(ctx, args) { [hang.Debug("fake", ["test": args[0]])] })])
}
`, cfg.Command[0], cfg.Command[1]))
	files := writeFiles(t, map[string]string{"a.fake": "fn one\nx\n"})
	m, err := Open([]string{filepath.Join(files, "a.fake")}, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second,
		Servers: []hlsp.ServerConfig{lsptest.Config(".fake", "HANG_FAKE_LSP_RUNNABLES="+files)}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 20)
	d.until("the debug lens", func() bool {
		for _, l := range m.b.lenses.list {
			if l.cmd.Command == "fake.debug" {
				return true
			}
		}
		return false
	})
	d.press("space a")
	d.until("the actions", func() bool { return m.picker != nil })
	d.press(keysOfText("Debug") + " enter")
	d.until("the test launched", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "testing one") {
				return true
			}
		}
		return false
	})
}

// hang.Debug from a key binding debugs with the shown file's debugger
// when it names none, {file} standing for the file.
func TestDebugEffect(t *testing.T) {
	cfg := daptest.Config()
	t.Setenv(strings.SplitN(cfg.Env[0], "=", 2)[0], "1")
	dir := configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	const fake = hang.debugger("fake", [%q, %q], [".prog"], ["program": "{file}"])
	return hang.apply(config, [fake, hang.Binding(hang.normal, "space z", "Debug", fn(ctx) { [hang.Debug("", ["test": "{file}"])] })])
}
`, cfg.Command[0], cfg.Command[1]))
	files := writeFiles(t, map[string]string{"main.prog": "a\n"})
	main := filepath.Join(files, "main.prog")
	m, err := Open([]string{main}, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 80, 20)
	d.press("space z")
	d.until("the test launched", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "testing "+main) {
				return true
			}
		}
		return false
	})
}

// :debug-stop while the debugger is still starting gives up on it, and
// closing hang does not wait for an adapter that never answers.
func TestDebugStopWhileStarting(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\n"})
	silent := Debugger{Config: dap.Config{Name: "silent", Command: []string{"sleep", "30"}}, Files: []string{".prog"}, Launch: map[string]any{"program": "{file}"}}
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{silent}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press(": " + keysOfText("debug-start") + " enter")
	if m.debugStarting == nil {
		t.Fatalf("not starting: %q", m.message)
	}
	d.press(": " + keysOfText("debug-stop") + " enter")
	if m.debugStarting != nil || m.debug != nil || m.message != "debugging stopped while starting" {
		t.Fatalf("after :debug-stop: starting %v, message %q", m.debugStarting != nil, m.message)
	}
	// Again, then closing hang while it starts.
	d.press(": " + keysOfText("debug-start") + " enter")
	closed := make(chan struct{})
	go func() { m.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("closing hang waits for the silent adapter")
	}
}
