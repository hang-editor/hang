package app

import (
	tea "charm.land/bubbletea/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"

	"github.com/hang-editor/hang/internal/config"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/syntax"
)

const testCavefile = "mod user.config\n\nimport cave\n\n@cave.Package()\ndata Config {}\n"

// commandsImport imports hang.commands for a test config that uses it.
func commandsImport(body string) string {
	if strings.Contains(body, "commands.") {
		return "import hang.commands\n"
	}
	return ""
}

func configDir(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"Cavefile":    testCavefile,
		"config.zirr": "mod user.config\n\nimport hang\n" + commandsImport(body) + "import strings\n\n" + body,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func withPlugins(t *testing.T, dir, contents string) *Model {
	t.Helper()
	m := New("test.txt", contents, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
	t.Cleanup(func() { m.host.Close() })
	return sized(m, 40, 6)
}

const plugins = `
fn configure(config: hang.Config) -> hang.Config {
	return hang.Config([
		hang.Binding("normal", "space u", "Uppercase", fn(ctx) { hang.replaceEach(ctx, strings.toUpper) }),
		hang.Key("normal", "Z", commands.MoveNextWordStart()),
		hang.Unbind("normal", "w"),
		hang.Binding("normal", "space n", "Notify", fn(ctx) { [hang.Notify("hello"), hang.Run(commands.SelectAll())] }),
		hang.Binding("normal", "space l", "Hangs", fn(ctx) {
			for true { const busy = 1 }
			return []
		}),
	], config.servers, config.theme, config.options, config.agents)
}
`

func TestPluginBindings(t *testing.T) {
	m := withPlugins(t, configDir(t, plugins), "one two")
	if m.isError {
		t.Fatalf("config failed: %s", m.message)
	}
	press(m, "Z space u") // Z selects "one "
	if got := m.b.ed.Text().String(); got != "ONE two" {
		t.Fatalf("text %q", got)
	}
	press(m, "u")
	if got := m.b.ed.Text().String(); got != "one two" {
		t.Errorf("a plugin's edit is one undo step, got %q", got)
	}
	press(m, "g h w")
	if r := m.b.ed.Selection().PrimaryRange(); r.Head != 1 {
		t.Errorf("w should be unbound, selection %+v", r)
	}
	press(m, "space n")
	if m.message != "hello" || m.b.ed.Selection().PrimaryRange().To() != 7 {
		t.Errorf("message %q selection %+v", m.message, m.b.ed.Selection())
	}
	sized(m, 60, 30)
	sized(m, 80, 40) // room for the whole space popup
	press(m, "space")
	if !strings.Contains(frame(m), "Uppercase") {
		t.Errorf("the space popup should list the plugin's help:\n%s", frame(m))
	}
}

func TestStuckPluginKeepsTheEditorResponsive(t *testing.T) {
	m := withPlugins(t, configDir(t, plugins), "abc")
	m.opts.PluginWait = 20 * time.Millisecond
	start := time.Now()
	press(m, "space l")
	if waited := time.Since(start); waited > 500*time.Millisecond {
		t.Fatalf("a stuck plugin held the key press for %v", waited)
	}
	if m.busy == "" || !strings.Contains(frame(m), "[plugin running]") {
		t.Error("a slow plugin should be shown as running")
	}
	press(m, "i x esc")
	if got := m.b.ed.Text().String(); got != "xabc" {
		t.Errorf("typing goes on, got %q", got)
	}
	press(m, "space u")
	if !m.isError || !strings.Contains(m.message, "still running; :config-reload stops waiting for it") {
		t.Errorf("message %q", m.message)
	}
	press(m, ": c o n f i g - r e l o a d enter")
	if m.busy != "" || m.isError {
		t.Errorf("reloading frees the plugins: busy %q message %q", m.busy, m.message)
	}
	press(m, "space u")
	if got := m.b.ed.Text().String(); got != "xAbc" { // the selection is on "a"
		t.Errorf("text %q", got)
	}
}

func TestSlowAnswerIsDroppedAfterAnEdit(t *testing.T) {
	m := withPlugins(t, configDir(t, plugins), "abc")
	d := pluginDone{result: config.Result{Effects: []config.Effect{config.Notify{Message: "late"}}}, version: m.b.ed.Version(), host: m.host}
	m.busy = "x"
	press(m, "i y esc")
	m.Update(d)
	if !m.isError || !strings.Contains(m.message, "dropped") || m.busy != "" {
		t.Errorf("message %q busy %q", m.message, m.busy)
	}
}

func TestBrokenConfigFallsBackToDefaults(t *testing.T) {
	dir := configDir(t, "fn configure(config: hang.Config) -> hang.Config {\n\treturn config +\n}\n")
	m := withPlugins(t, dir, "one two")
	if !m.isError || !strings.Contains(m.message, "config.zirr:") {
		t.Fatalf("message %q", m.message)
	}
	press(m, "w")
	if r := m.b.ed.Selection().PrimaryRange(); r.Head != 4 {
		t.Errorf("the default keys still work, selection %+v", r)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.zirr"), []byte("mod user.config\n\nimport hang\n\n"+
		"@hang.Command(\"what\")\ndata What {}\n\n"+
		"fn configure(config: hang.Config) -> hang.Config {\n\treturn hang.apply(config, [hang.Key(\"normal\", \"x\", What())])\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	press(m, ": c o n f i g - r e l o a d enter")
	if !m.isError || !strings.Contains(m.message, `no command "what"`) {
		t.Errorf("message %q", m.message)
	}
}

func TestConfigTheme(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Theme("ansi", ["blue": "#123456"])])
}
`), "x")
	if m.isError {
		t.Fatalf("config failed: %s", m.message)
	}
	if m.theme != "config" || themes["config"].Blue != "#123456" || themes["config"].Red != themes["ansi"].Red {
		t.Errorf("theme %q: %+v", m.theme, themes["config"])
	}
	m = withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Theme("", ["nonsense": "1"])])
}
`), "x")
	if !m.isError || !strings.Contains(m.message, "nonsense") {
		t.Errorf("unknown role: %q", m.message)
	}
	// A config without colors keeps the default.
	m = withPlugins(t, configDir(t, plugins), "x")
	if m.theme != DefaultTheme {
		t.Errorf("theme without colors: %q", m.theme)
	}
}

func TestConfigOptions(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Options(["soft-wrap.enable": true, "scrolloff": 5])])
}
`), "x")
	if m.isError {
		t.Fatalf("config failed: %s", m.message)
	}
	if !m.softWrap || m.scrolloff != 5 {
		t.Errorf("options not applied: softWrap %v scrolloff %d", m.softWrap, m.scrolloff)
	}
	m = withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Options(["scrolloff": "many"]), hang.Options(["nope": 1])])
}
`), "x")
	if !m.isError || !strings.Contains(m.message, "and 1 more") {
		t.Errorf("bad options: %q (%v)", m.message, m.configErr)
	}
	if m.configErr == nil || !strings.Contains(m.configErr.Error(), "unknown option nope") || !strings.Contains(m.configErr.Error(), "scrolloff takes a number") {
		t.Errorf("all errors kept: %v", m.configErr)
	}
}

func TestOptionCommands(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{}), 40, 8)
	cmdline(m, "set scrolloff 7")
	cmdline(m, "get scrolloff")
	if m.message != "7" || m.scrolloff != 7 {
		t.Errorf("scrolloff: %q", m.message)
	}
	cmdline(m, "toggle scrolloff")
	if !m.isError {
		t.Error("toggling a number should fail")
	}
	cmdline(m, "set text-width 20")
	cmdline(m, "get text-width")
	if m.message != "20" {
		t.Errorf("text-width: %q", m.message)
	}
	cmdline(m, "set indent-style 2")
	cmdline(m, "get indent-style")
	if m.message != "2 spaces" {
		t.Errorf("indent-style: %q", m.message)
	}
}

func TestExecuteBinding(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Key(hang.normal, "space G", commands.SetOption("scrolloff", "7")),
	])
}
`), "one two")
	if m.isError {
		t.Fatalf("config failed: %s", m.message)
	}
	press(m, "space G")
	if m.scrolloff != 7 || m.isError {
		t.Errorf("scrolloff %d, message %q", m.scrolloff, m.message)
	}
	sized(m, 80, 40)
	press(m, "esc space")
	if !strings.Contains(frame(m), ":set-option scrolloff 7") {
		t.Errorf("the space popup shows the line as help:\n%s", frame(m))
	}
}

func TestPluginPicks(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space o", "Outline", fn(ctx) {
			[hang.Pick("Outline", [
				hang.Choice("Fruits", 0, fn(c) { [hang.Notify("fruits")] }),
				hang.Choice("apple", 1, fn(c) { [hang.Notify("picked apple")] }),
				hang.choose("Scroll margin", commands.SetOption("scrolloff", "9")),
			])]
		}),
	])
}
`), "one two")
	if m.isError {
		t.Fatalf("config failed: %s", m.message)
	}
	sized(m, 60, 12)
	press(m, "space o")
	if m.picker == nil || m.picker.Title != "Outline" {
		t.Fatalf("no picker; message %q", m.message)
	}
	if got := strings.Join(m.picker.Matches(), "|"); got != "Fruits|Scroll margin" {
		t.Errorf("the tree shows %s", got)
	}
	press(m, "right down enter")
	if m.picker != nil || m.message != "picked apple" {
		t.Errorf("choosing apple: message %q", m.message)
	}
	// hang.choose runs a command line.
	press(m, "space o m a r enter")
	if m.scrolloff != 9 {
		t.Errorf(":set did not run: scrolloff %d, message %q", m.scrolloff, m.message)
	}
}

func TestHooks(t *testing.T) {
	cfg := configDir(t, `

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.On(hang.Opened(), fn(ctx) { [hang.Notify("opened " + ctx.path)] }),
		// A save hook that edits and writes again: the write must not
		// set off the hook once more.
		hang.On(hang.Saved(), fn(ctx) {
			[hang.Edit([hang.Change(0, 0, "!")]), hang.Run(commands.Write("")), hang.Notify("saved " + ctx.path)]
		}),
	])
}
`)
	dir := writeFiles(t, map[string]string{"a.txt": "one\n", "b.txt": "two\n"})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{ConfigDir: cfg, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.host.Close() })
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 10)
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d.run(func() tea.Msg { return tea.WindowSizeMsg{Width: 80, Height: 10} }) // a message lets the hooks run
	if m.message != "opened "+a {
		t.Errorf("after opening: %q", m.message)
	}
	d.press("space space") // nothing new: no hook
	d.press(": b n enter")
	if m.message != "opened "+b {
		t.Errorf("after showing b: %q", m.message)
	}
	d.press(": b p enter")
	if strings.HasPrefix(m.message, "opened") {
		t.Errorf("a was announced twice: %q", m.message)
	}
	d.press(": w enter")
	if m.message != "saved "+a {
		t.Errorf("after :w: %q", m.message)
	}
	if data, _ := os.ReadFile(a); string(data) != "!one\n" {
		t.Errorf("a.txt is %q: the hook's write should save its edit, once", data)
	}
}

func TestUnknownHookEvent(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.On("closed", fn(ctx) { [] })])
}
`), "x")
	if !m.isError || !strings.Contains(m.message, "Event") {
		t.Errorf("message %q", m.message)
	}
}

func TestSpawn(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space o", "Sort", fn(ctx) {
			const sel = ctx.selections()[0]
			return [hang.Spawn(["sort"], ctx.text(sel), fn(later, out) { hang.replaceEach(later, fn(s) { out.stdout }) })]
		}),
		hang.Binding(hang.normal, "space e", "Fail", fn(ctx) {
			[hang.Spawn(["sh", "-c", "echo oops >&2; exit 3"], "", fn(later, out) {
				if out.code == 3 { [hang.Notify("failed: " + strings.trim(out.stderr))] } else { [hang.Notify("other")] }
			})]
		}),
		hang.Binding(hang.normal, "space n", "Missing", fn(ctx) {
			[hang.Spawn(["hang-no-such-program"], "", fn(later, out) {
				if out.code == -1 { [hang.Notify("could not start")] } else { [hang.Notify("started?")] }
			})]
		}),
	])
}
`), "b\na\nc\n")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.press("%")
	d.press("space o")
	d.until("the sorted text", func() bool { return m.b.ed.Text().String() == "a\nb\nc\n" })
	d.press("space e")
	d.until("the failure", func() bool { return m.message == "failed: oops" })
	d.press("space n")
	d.until("the missing program", func() bool { return m.message == "could not start" })
}

func TestInsertSequenceTimeout(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Key(hang.insert, "j k", commands.NormalMode()), hang.Options(["key-timeout": 50])])
}
`), "")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.press("i a j k")
	if m.b.ed.Mode().Name != "normal" || m.b.ed.Text().String() != "a" {
		t.Fatalf("j k: mode %s text %q", m.b.ed.Mode().Name, m.b.ed.Text().String())
	}
	d.press("i j")
	if m.b.ed.Text().String() != "a" {
		t.Fatalf("j waits: %q", m.b.ed.Text().String())
	}
	d.until("the timeout types j", func() bool { return m.b.ed.Text().String() == "aj" })
	d.press("k") // after the timeout k is a letter again
	if m.b.ed.Text().String() != "ajk" || m.b.ed.Mode().Name != "insert" {
		t.Errorf("text %q mode %s", m.b.ed.Text().String(), m.b.ed.Mode().Name)
	}
}

func TestPluginModes(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space m", "Words mode", fn(ctx) { [hang.Enter("words")] }),
		hang.Key("words", "n", commands.MoveNextWordStart()),
		hang.Binding("words", "i", "Insert", fn(ctx) { [hang.Enter(hang.insert)] }),
		hang.Binding(hang.normal, "space z", "Nowhere", fn(ctx) { [hang.Enter("nowhere")] }),
	])
}
`), "one two three four")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	sized(m, 60, 6)
	press(m, "space m")
	if m.b.ed.Mode().Name != "words" || !strings.Contains(frame(m), "WORDS") {
		t.Fatalf("mode %s:\n%s", m.b.ed.Mode().Name, frame(m))
	}
	press(m, "2 n")
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 4 {
		t.Errorf("2 n selects %+v", r)
	}
	press(m, "x") // not bound in words: nothing happens
	if m.b.ed.Mode().Name != "words" || m.b.ed.Text().String() != "one two three four" {
		t.Errorf("x in words: %s %q", m.b.ed.Mode().Name, m.b.ed.Text().String())
	}
	press(m, "esc")
	if m.b.ed.Mode().Name != "normal" {
		t.Errorf("esc leaves to %s", m.b.ed.Mode().Name)
	}
	press(m, "space m i")
	if m.b.ed.Mode().Name != "insert" || m.b.ed.Depth() != 0 {
		t.Errorf("entering insert: %s, %d modes on top", m.b.ed.Mode().Name, m.b.ed.Depth())
	}
	press(m, "esc space z")
	if !m.isError || !strings.Contains(m.message, `there is no mode "nowhere"`) {
		t.Errorf("message %q", m.message)
	}
}

func TestPanels(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space o", "Outline", fn(ctx) { [hang.Panel("outline", "first\nsecond")] }),
		hang.Binding(hang.normal, "space O", "Outline again", fn(ctx) { [hang.Panel("outline", "third")] }),
	])
}
`), "text")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	sized(m, 60, 16)
	press(m, "space o")
	if len(m.windows()) != 2 || m.b != m.windows()[1].b {
		t.Fatalf("windows %d, focused %q: the new panel should have the focus", len(m.windows()), m.b.name())
	}
	f := frame(m)
	if !strings.Contains(f, "[outline]") || !strings.Contains(f, "second") {
		t.Errorf("the panel:\n%s", f)
	}
	press(m, "space O")
	panel := m.windows()[1].b
	if len(m.windows()) != 2 || panel.ed.Text().String() != "third" || panel.ed.Modified(panel.saved) {
		t.Errorf("again: %d windows, text %q", len(m.windows()), panel.ed.Text().String())
	}
	press(m, "ctrl+w j i x esc")
	if panel.ed.Text().String() != "third" {
		t.Errorf("the panel is read-only: %q", panel.ed.Text().String())
	}
}

// A styled panel colors its pieces, and enter on a line runs its function
// in the window the panel was shown from.
func TestStyledPanels(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	const found = hang.Line([hang.Piece("main.go", "string"), hang.Piece(":3", "")], fn(ctx) { [hang.Edit([hang.Change(0, 0, "chosen ")])] })
	const done = hang.Line([hang.Piece("done", "comment")], hang.nothing)
	return hang.apply(config, [
		hang.Binding(hang.normal, "space o", "Results", fn(ctx) { [hang.StyledPanel("results", [found, done])] }),
		hang.Binding(hang.normal, "space O", "Bad", fn(ctx) { [hang.StyledPanel("bad", [hang.Line([hang.Piece("x", "red")], hang.nothing)])] }),
	])
}
`), "text")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	sized(m, 60, 16)
	press(m, "space o")
	if len(m.windows()) != 2 || m.b != m.windows()[1].b {
		t.Fatalf("windows %d, focused %q: the new panel should have the focus", len(m.windows()), m.b.name())
	}
	panel := m.windows()[1].b
	want := []syntax.Span{{From: 0, To: 7, Class: syntax.String}, {From: 10, To: 14, Class: syntax.Comment}}
	if panel.ed.Text().String() != "main.go:3\ndone" || !slices.Equal(panel.hl.Spans, want) {
		t.Errorf("text %q, spans %v", panel.ed.Text().String(), panel.hl.Spans)
	}
	press(m, "ctrl+w j j enter")
	if m.b.path != "test.txt" || m.b.ed.Text().String() != "text" || m.isError {
		t.Errorf("enter on a line that does nothing: focused %q, text %q, %q", m.b.name(), m.b.ed.Text().String(), m.message)
	}
	press(m, "ctrl+w j k enter")
	if m.b.path != "test.txt" || m.b.ed.Text().String() != "chosen text" {
		t.Errorf("enter on a line: focused %q, text %q (%s)", m.b.name(), m.b.ed.Text().String(), m.message)
	}
	press(m, "space o")
	if panel.hl.Spans == nil || len(m.windows()) != 2 {
		t.Errorf("shown again: spans %v, %d windows", panel.hl.Spans, len(m.windows()))
	}

	press(m, "space O")
	if !m.isError || !strings.Contains(m.message, `there is no style "red"; styles are keyword, type`) {
		t.Errorf("a style that does not exist: %q", m.message)
	}
}

// A mistyped name in the config gets the nearest real one suggested.
func TestConfigTypoSuggestion(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Options(["scrolof": 5]), hang.Theme("", ["selction": "#ff0000"])])
}
`), "x")
	if m.configErr == nil || !strings.Contains(m.configErr.Error(), "unknown option scrolof (did you mean scrolloff?)") ||
		!strings.Contains(m.configErr.Error(), "selction (did you mean selection?)") {
		t.Errorf("errors: %v", m.configErr)
	}
	m, _ = Open(nil, Options{})
	sized(m, 80, 10)
	press(m, ": "+keysOfText("set mosue false")+" enter")
	if m.message != "unknown option mosue (did you mean mouse?)" {
		t.Errorf(":set: %q", m.message)
	}
}

func TestDidYouMean(t *testing.T) {
	names := []string{"mouse", "scrolloff", "rulers", "cursorline"}
	for in, want := range map[string]string{
		"mosue": " (did you mean mouse?)", "Scrollof": " (did you mean scrolloff?)",
		"xyz": "", "cursor": "", "ruler": " (did you mean rulers?)",
	} {
		if got := didYouMean(in, names); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// Mistyped command and server names get a suggestion too.
func TestConfigTypoCommandAndServer(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Key("normal", "Z", hang.MoveNextWordStrat())])
}
`), "x")
	if m.configErr == nil || !strings.Contains(m.configErr.Error(), "MoveNextWordStrat") {
		t.Errorf("command: %v", m.configErr)
	}
	m = New("test.txt", "x", Options{ConfigDir: configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Settings("gopl", ["staticcheck": true])])
}
`), Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second,
		Servers: []hlsp.ServerConfig{{Name: "gopls", Command: []string{"hang-test-no-such-server"}, Files: map[string]string{".go": "go"}}}})
	if m.configErr == nil || !strings.Contains(m.configErr.Error(), "no language server is named gopl (did you mean gopls?)") {
		t.Errorf("server: %v", m.configErr)
	}
	sized(m, 80, 10)
	press(m, ": "+keysOfText("wrtie")+" enter")
	if m.message != `no command "wrtie" (did you mean write?)` {
		t.Errorf(": command: %q", m.message)
	}
}

// A hang.Branch's children are asked for when it is opened, once.
func TestPluginPickBranches(t *testing.T) {
	m := withPlugins(t, configDir(t, `import fmt

var asked = 0

fn numbers(prefix: String, depth: Int) -> [hang.AnyChoice] {
	asked += 1
	return for n <- [1, 2] {
		const label = prefix + "." + fmt.sprint(n)
		if depth < 2 {
			hang.Branch(label, 0, fn(c) { [hang.Notify("picked " + label)] }, fn(c) { numbers(label, depth + 1) })
		} else {
			hang.Choice(label, 0, fn(c) { [hang.Notify("picked " + label + " after " + fmt.sprint(asked) + " asks")] })
		}
	}
}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Binding(hang.normal, "space o", "Numbers", fn(ctx) {
		[hang.Pick("Numbers", [hang.Branch("n", 0, fn(c) { [hang.Notify("n")] }, fn(c) { numbers("n", 1) })])]
	})])
}
`), "x")
	if m.isError {
		t.Fatalf("config failed: %s", m.message)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space o")
	if got := strings.Join(m.picker.Matches(), "|"); got != "n" {
		t.Fatalf("before opening: %s", got)
	}
	d.press("right")
	d.until("n's children", func() bool { return strings.Join(m.picker.Matches(), "|") == "n|n.1|n.2" })
	d.press("down right")
	d.until("n.1's children", func() bool { return strings.Join(m.picker.Matches(), "|") == "n|n.1|n.1.1|n.1.2|n.2" })
	// Closing and opening again asks no more.
	d.press("left right down enter")
	if m.picker != nil || m.message != "picked n.1.1 after 2 asks" {
		t.Errorf("message %q", m.message)
	}
}

// The starter config writes out options and a theme as hang's defaults
// to change, so loading it must change none of them.
func TestStarterConfigKeepsDefaults(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hang")
	if err := config.Init(dir); err != nil {
		t.Fatal(err)
	}
	// The built-in servers, which it changes: none serves a .txt file.
	m := New("test.txt", "text", Options{ConfigDir: dir, Servers: hlsp.Defaults(),
		Config: config.Options{RegistryFS: memfs.New(), Servers: hlsp.Defaults()}, PluginWait: time.Second})
	t.Cleanup(func() { m.host.Close() })
	if m.isError || m.configErr != nil {
		t.Fatalf("config: %v %s", m.configErr, m.message)
	}
	plain := New("test.txt", "text", Options{})
	for _, name := range []string{"scrolloff", "soft-wrap.enable"} {
		if got, want := options[name].get(m), options[name].get(plain); got != want {
			t.Errorf("%s: the starter config sets %s, hang's default is %s", name, got, want)
		}
	}
	if m.theme != DefaultTheme {
		t.Errorf("theme %q", m.theme)
	}
}

// A mode close to one of hang's is a typo, not a new plugin mode.
func TestConfigTypoMode(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Key("nromal", "Z", commands.MoveNextWordStart()),
		hang.Key("surround", "s", commands.MoveNextWordStart()),
	])
}
`), "x")
	if m.configErr == nil || !strings.Contains(m.configErr.Error(), `there is no mode "nromal" (did you mean normal?)`) {
		t.Errorf("typo: %v", m.configErr)
	}
	if strings.Contains(m.configErr.Error(), "surround") {
		t.Errorf("a plugin mode taken for a typo: %v", m.configErr)
	}
}

// Overrides from the environment and command line win over the config,
// after a reload too, and name what is wrong with them.
func TestConfigOverrides(t *testing.T) {
	servers := []hlsp.ServerConfig{
		{Name: "gopls", Command: []string{"hang-test-no-such-server"}, Files: map[string]string{".go": "go"}},
		{Name: "copilot", Command: []string{"hang-test-no-such-server"}, Files: map[string]string{"*": ""}},
	}
	dir := configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Theme("ansi", [:]), hang.Options(["scrolloff": 1])])
}
`)
	m := New("test.txt", "x", Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second, Servers: servers,
		Overrides: Overrides{Theme: "tokyonight-day", Set: []string{"scrolloff=7"}, Unserve: []string{"copilot"}}})
	check := func(when string) {
		t.Helper()
		if m.configErr != nil {
			t.Fatalf("%s: %v", when, m.configErr)
		}
		if m.theme != "tokyonight-day" || m.scrolloff != 7 || len(m.serverConfigs) != 1 || m.serverConfigs[0].Name != "gopls" {
			t.Errorf("%s: theme %s, scrolloff %d, servers %v", when, m.theme, m.scrolloff, m.serverConfigs)
		}
	}
	check("at start")
	m.loadConfig()
	check("after a reload")

	// Without a config, overrides still apply; mistakes are reported.
	m = New("test.txt", "x", Options{Servers: servers, Overrides: Overrides{Set: []string{"scrolof=7"}, Unserve: []string{"copilto"}}})
	if m.configErr == nil || !strings.Contains(m.configErr.Error(), "unknown option scrolof (did you mean scrolloff?)") ||
		!strings.Contains(m.configErr.Error(), "no language server is named copilto (did you mean copilot?)") {
		t.Errorf("mistakes: %v", m.configErr)
	}
}

// A config adds a command of its own: keys and hang.Run take it with its
// arguments, : runs it by name, and the palette lists it with its help.
func TestConfigCommands(t *testing.T) {
	m := withPlugins(t, configDir(t, `
// Surrounds every selection with a pair.
@hang.Command("surround")
@hang.RunEffects(fn(ctx, cmd) { hang.replaceEach(ctx, fn(s) { cmd.open + s + cmd.close }) })
data Surround {
	open: String
	close: String
}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Commands([Surround]),
		hang.Key(hang.normal, "space z", Surround("(", ")")),
		hang.Binding(hang.normal, "space Z", "Brackets", fn(ctx) { [hang.Run(Surround("[", "]"))] }),
	])
}
`), "one two")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.press("w") // "one "
	d.press("space z")
	if got := m.b.ed.Text().String(); got != "(one )two" {
		t.Fatalf("space z: %q", got)
	}
	d.press("space Z")
	if got := m.b.ed.Text().String(); got != "[(one )]two" {
		t.Fatalf("space Z: %q", got)
	}
	d.press(": " + keysOfText("surround < >") + " enter")
	if got := m.b.ed.Text().String(); got != "<[(one )]>two" {
		t.Fatalf(":surround: %q, %q", got, m.message)
	}
	d.press("space ?")
	d.press(keysOfText("surround"))
	if got := m.picker.Matches(); len(got) == 0 || !strings.Contains(got[0], ":surround open close") || !strings.Contains(got[0], "Surrounds every selection with a pair.") {
		t.Errorf("palette %q", got)
	}
}

func TestConfigCommandNamedAsHangsOwn(t *testing.T) {
	m := withPlugins(t, configDir(t, `
@hang.Command("write")
@hang.RunEffects(fn(ctx, cmd) { [] })
data MyWrite {}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Commands([MyWrite])])
}
`), "x")
	if m.configErr == nil || !strings.Contains(m.configErr.Error(), `hang has a command "write" already`) {
		t.Errorf("config error %v", m.configErr)
	}
}

// A command value runs with its fields as given, spaces and all: no
// command line is written and read back in between.
func TestCommandValuesKeepTheirFields(t *testing.T) {
	m := withPlugins(t, configDir(t, `
@hang.Command("wrap")
@hang.RunEffects(fn(ctx, cmd) { hang.replaceEach(ctx, fn(s) { cmd.open + s + cmd.close }) })
data Wrap {
	open: String
	close: String
}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Commands([Wrap]),
		hang.Key(hang.normal, "space z", commands.Replace("one two", "1  2")),
		hang.Binding(hang.normal, "space Z", "Set", fn(ctx) { [hang.Run(commands.SetOption("rulers", "80 100"))] }),
	])
}
`), "one two one\n")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.press("space z")
	if m.picker == nil || m.picker.Len() != 1 {
		t.Fatalf("one match of %q: %v %q", "one two", m.picker, m.message)
	}
	d.press("enter")
	if got := m.b.ed.Text().String(); got != "1  2 one\n" {
		t.Errorf("replaced: %q", got)
	}
	d.press("space Z")
	if got := options["rulers"].get(m); got != "80,100" || m.isError {
		t.Errorf("rulers %s, %q", got, m.message)
	}
	// Typed, a field but the last is quoted when it has spaces; the last
	// is the rest of the line as written.
	d.press("g g x : " + keysOfText(`wrap "< " >  >`) + " enter")
	if got := m.b.ed.Text().String(); got != "< 1  2 one\n>  >" {
		t.Errorf(":wrap: %q, %q", got, m.message)
	}
}

// A typed path with spaces is quoted.
func TestTypedQuotedPath(t *testing.T) {
	dir := t.TempDir()
	m := sized(New("", "text\n", Options{Root: dir}), 80, 12)
	p := filepath.Join(dir, "my file.txt")
	press(m, ": "+keysOfText(`write "`+p+`"`)+" enter")
	if got, err := os.ReadFile(p); err != nil || string(got) != "text\n" {
		t.Errorf("%q, %v, %q", got, err, m.message)
	}
}

// hang fills in a command's marked fields: the count, the selection, the
// next key and a line it asks for. : leaves them out of the arguments.
func TestFilledCommandFields(t *testing.T) {
	m := withPlugins(t, configDir(t, `
@hang.Command("pair")
@hang.RunEffects(fn(ctx, cmd) {
	hang.replaceEach(ctx, fn(s) {
		const n = if cmd.n == 3 { "3" } else { if cmd.n == 1 { "1" } else { "?" } }
		const same = if cmd.sel == s { "=" } else { "!" }
		cmd.key + s + cmd.key + cmd.label + n + same + cmd.extra
	})
})
data Pair {
	@hang.NextKey()
	key: String
	@hang.Prompt("label")
	label: String
	@hang.Count()
	n: Int
	@hang.Selection()
	sel: String
	extra: String
}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Commands([Pair]),
		hang.Key(hang.normal, "space z", Pair("", "", 0, "", "")),
	])
}
`), "one two")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.press("w 3 space z *")
	if label, _, open := m.b.ed.Prompt(); !open || label != "label" {
		t.Fatalf("no prompt: %q, %q, text %q", label, m.message, m.b.ed.Text().String())
	}
	d.press(keysOfText("L") + " enter")
	if got := m.b.ed.Text().String(); got != "*one *L3=two" {
		t.Fatalf("space z: %q, %q", got, m.message)
	}
	// Typed, fields not given are filled; given ones are kept.
	d.press("g g x : " + keysOfText("pair") + " enter + " + keysOfText("M") + " enter")
	if got := m.b.ed.Text().String(); got != "+*one *L3=two+M1=" {
		t.Errorf(":pair: %q, %q", got, m.message)
	}
	d.press("g g x : " + keysOfText("pair ! L 0 sel more") + " enter")
	if got := m.b.ed.Text().String(); got != "!+*one *L3=two+M1=!L1!more" {
		t.Errorf(":pair with fields: %q, %q", got, m.message)
	}
	// esc instead of the key cancels the command.
	before := m.b.ed.Text().String()
	d.press("space z esc")
	if got := m.b.ed.Text().String(); got != before || m.b.ed.PendingKeys() != nil {
		t.Errorf("cancelled: %q", got)
	}
	d.press(": " + keysOfText("echo ok") + " enter")
	if m.message != "ok" {
		t.Errorf("keys after the cancel: %q", m.message)
	}
}

// Built-in commands fill their keys and arguments as commands of a
// config do: given in the value, or asked for when empty.
func TestBuiltinCommandFields(t *testing.T) {
	m := withPlugins(t, configDir(t, `
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Key(hang.normal, "space z", commands.FindNextChar("o")),
		hang.Key(hang.normal, "space Z", commands.FindNextChar("")),
		hang.Key(hang.normal, "space q", commands.SurroundReplace("(", "[")),
		hang.Key(hang.normal, "space Q", commands.Replace("", "")),
	])
}
`), "a(b)c o1 o2 o3 x")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	cursor := func() int { return m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()) }
	d.press("space z")
	if got := cursor(); got != 6 {
		t.Errorf("space z: cursor %d", got)
	}
	d.press("g h 2 space z")
	if got := cursor(); got != 9 {
		t.Errorf("2 space z: cursor %d", got)
	}
	d.press("g h space Z x")
	if got := cursor(); got != 15 {
		t.Errorf("space Z x: cursor %d", got)
	}
	d.press("g h l l space q")
	if got := m.b.ed.Text().String(); got != "a[b]c o1 o2 o3 x" {
		t.Errorf("space q: %q", got)
	}
	d.press(": " + keysOfText("replace-char Y") + " enter")
	if got := m.b.ed.Text().String(); !strings.HasPrefix(got, "a[Y]c") {
		t.Errorf(":replace-char Y: %q", got)
	}
	// Arguments not given are asked for: the regex, then the text.
	d.press("space Q")
	if label, _, open := m.b.ed.Prompt(); !open || label != "replace" || m.promptLine() != "replace: " {
		t.Fatalf("prompt %q, shown as %q", label, m.promptLine())
	}
	d.press(keysOfText("o\\d") + " enter")
	if label, _, open := m.b.ed.Prompt(); !open || label != "with" {
		t.Fatalf("prompt %q", label)
	}
	d.press(keysOfText("_") + " enter")
	if m.picker == nil || m.picker.Len() != 3 {
		t.Fatalf("matches: %v %q", m.picker, m.message)
	}
	d.press("enter")
	if got := m.b.ed.Text().String(); got != "a[Y]c _ _ _ x" {
		t.Errorf("replaced: %q", got)
	}
	d.press(": " + keysOfText("goto") + " enter")
	if label, _, open := m.b.ed.Prompt(); !open || label != "go to line" {
		t.Errorf(":goto prompt %q", label)
	}
}

// Some built-in commands are written in Zirric (hang.builtinCommands):
// they work with the default config, and with a config that does not
// load, for which hang falls back to the default one.
func TestBuiltinCommandsInZirric(t *testing.T) {
	for name, dir := range map[string]string{
		"default": t.TempDir(),
		"broken":  configDir(t, "fn configure(config: hang.Config) -> hang.Config { return nope }\n"),
	} {
		t.Run(name, func(t *testing.T) {
			files := writeFiles(t, map[string]string{"a.txt": "Hello World\n"})
			m, err := Open([]string{filepath.Join(files, "a.txt")}, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			if name == "broken" && (m.configErr == nil || !strings.Contains(m.message, "config:")) {
				t.Errorf("the config's error: %v, %q", m.configErr, m.message)
			}
			d := drive(t, m)
			d.press("x ~")
			if got := m.b.ed.Text().String(); got != "hELLO wORLD\n" {
				t.Errorf("~: %q, %q", got, m.message)
			}
			d.press("alt+`")
			if got := m.b.ed.Text().String(); got != "HELLO WORLD\n" {
				t.Errorf("alt+`: %q", got)
			}
		})
	}
}

// A macro's keys are carried out one after another, effects included:
// a command written in Zirric, pressed or typed after :, changes the
// text before the macro's next key moves on.
func TestMacroReplaysEffectsInOrder(t *testing.T) {
	files := writeFiles(t, map[string]string{"a.txt": "ab\ncd\nef\ngh\n"})
	m, err := Open([]string{filepath.Join(files, "a.txt")}, Options{ConfigDir: t.TempDir(), Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.press("Q x ~ j g h Q")
	d.press("q")
	if got := m.b.ed.Text().String(); got != "AB\nCD\nef\ngh\n" {
		t.Errorf("replaying x ~ j g h: %q", got)
	}
	d.press(`" a Q x`)
	d.press(": ")
	d.press(keysOfText("switch-case"))
	d.press("enter j g h Q")
	d.press(`" a q`)
	if got := m.b.ed.Text().String(); got != "AB\nCD\nEF\nGH\n" {
		t.Errorf("replaying x :switch-case j g h: %q, %q", got, m.message)
	}
}

// An error of a macro's key stays shown after the macro's later keys.
func TestMacroKeepsItsError(t *testing.T) {
	files := writeFiles(t, map[string]string{"a.txt": "ab\ncd\n"})
	m, err := Open([]string{filepath.Join(files, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.press("Q / z z z enter j Q g g q")
	if !m.isError || m.message == "" {
		t.Errorf("after the macro: %q, error %v", m.message, m.isError)
	}
	if line := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Head); line != 1 {
		t.Errorf("the macro went on to line %d, want 1", line)
	}
}

// . repeats the last insert through the app, as a pressed key would.
func TestRepeatLastInsertInApp(t *testing.T) {
	files := writeFiles(t, map[string]string{"a.txt": "ab\ncd\nef\n"})
	m, err := Open([]string{filepath.Join(files, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.press("A ; esc j . j .")
	if got := m.b.ed.Text().String(); got != "ab;\ncd;\nef;\n" {
		t.Errorf("A ; esc j . j .: %q, %q", got, m.message)
	}
	d.press("u")
	if got := m.b.ed.Text().String(); got != "ab;\ncd;\nef\n" {
		t.Errorf("u after .: %q", got)
	}
}

// :config-open creates the starter config when there is none, opens it,
// and :config-reload then runs it; an existing config is left alone.
func TestConfigOpenCreatesTheConfig(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hang")
	// The built-in servers, which it changes: none serves a .txt file.
	m := sized(New("test.txt", "x", Options{ConfigDir: dir, Servers: hlsp.Defaults(),
		Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Second}), 80, 20)
	t.Cleanup(func() {
		if m.host != nil {
			m.host.Close()
		}
	})
	cmdline(m, "config-open")
	if m.isError || !strings.HasPrefix(m.message, "Created the config in "+dir) {
		t.Fatalf("message %q", m.message)
	}
	if got := filepath.Base(m.b.path); got != "config.zirr" || !strings.Contains(m.b.ed.Text().String(), "fn configure") {
		t.Fatalf("shows %s:\n%s", m.b.path, m.b.ed.Text().String())
	}
	cmdline(m, "config-reload")
	if m.isError {
		t.Fatalf("reloading the starter config: %s", m.message)
	}
	cmdline(m, "buffer-previous")
	press(m, "% space u") // the starter config's binding
	if got := m.b.ed.Text().String(); got != "X" {
		t.Errorf("the starter config's space u: %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "Cavefile"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.message = ""
	cmdline(m, "config-open")
	if data, _ := os.ReadFile(filepath.Join(dir, "Cavefile")); strings.HasPrefix(m.message, "Created") || string(data) != "mine" {
		t.Errorf("an existing config: %q, Cavefile %q", m.message, data)
	}
}
