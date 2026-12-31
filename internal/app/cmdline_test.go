package app

import (
	"github.com/hang-editor/hang/internal/text"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Every name runCommand and typedCommand switch on is in typableCommands
// (or is an alias), so completion offers it, and nothing more.
func TestTypableCommandsAreComplete(t *testing.T) {
	fs := token.NewFileSet()
	files, _ := filepath.Glob("*.go")
	seen := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || (fn.Name.Name != "runCommandWith" && fn.Name.Name != "typedCommand") {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				sw, ok := n.(*ast.SwitchStmt)
				if !ok {
					return true
				}
				if id, ok := sw.Tag.(*ast.Ident); !ok || id.Name != "name" {
					return true
				}
				for _, c := range sw.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						if l, ok := e.(*ast.BasicLit); ok {
							s, _ := strconv.Unquote(l.Value)
							seen[s] = true
						}
					}
				}
				return false
			})
		}
	}
	if len(seen) < 50 {
		t.Fatalf("found only %d command names", len(seen))
	}
	for name := range seen {
		if _, ok := typableCommands[name]; !ok {
			t.Errorf("%q is missing from typableCommands", name)
		}
	}
	for name := range typableCommands {
		if !seen[name] {
			t.Errorf("typableCommands lists %q, which no command answers to", name)
		}
	}
	for alias, name := range commandAliases {
		if !seen[name] {
			t.Errorf("alias %q points to unknown %q", alias, name)
		}
	}
}

func TestCommandLineCompletion(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{}), 60, 10)
	complete := func(in string) (int, []string) { return m.completeCommandLine(":", in) }
	if _, got := complete("them"); !slices.Equal(got, []string{"theme"}) {
		t.Errorf("command: %q", got)
	}
	if start, got := complete("theme tokyo"); start != 6 || !slices.Equal(got, []string{"tokyonight", "tokyonight-day"}) {
		t.Errorf("theme: %d %q", start, got)
	}
	if _, got := complete("set soft"); !slices.Equal(got, []string{"soft-wrap.enable"}) {
		t.Errorf("option: %q", got)
	}
	if _, got := complete("set soft-wrap.enable t"); !slices.Equal(got, []string{"true"}) {
		t.Errorf("option value: %q", got)
	}
	if _, got := complete("lang g"); !slices.Contains(got, "go") || slices.Contains(got, "python") {
		t.Errorf("language: %q", got)
	}
	if _, got := m.completeCommandLine("search:", "x"); got != nil {
		t.Errorf("other prompts: %q", got)
	}
}

func TestFileCompletion(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"alpha.txt", "alps/x", ".hidden"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	got := completeFiles(dir+"/al", os.ReadDir)
	if !slices.Equal(got, []string{dir + "/alpha.txt", dir + "/alps/"}) {
		t.Errorf("files: %q", got)
	}
	if got := completeFiles(dir+"/", os.ReadDir); slices.Contains(got, dir+"/.hidden") {
		t.Errorf("hidden files offered: %q", got)
	}
	if got := completeFiles(dir+"/.h", os.ReadDir); !slices.Equal(got, []string{dir + "/.hidden"}) {
		t.Errorf("hidden files asked for: %q", got)
	}
}

func TestPromptEditing(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{}), 60, 10)
	input := func() string { _, in, _ := m.b.ed.Prompt(); return in }
	press(m, ": t h e m tab")
	if input() != "theme" {
		t.Errorf("tab: %q", input())
	}
	press(m, "space t o k y o tab tab")
	if input() != "theme tokyonight-day" {
		t.Errorf("tab twice: %q", input())
	}
	press(m, "shift+tab")
	if input() != "theme tokyonight" {
		t.Errorf("shift+tab: %q", input())
	}
	press(m, "ctrl+w")
	if input() != "theme " {
		t.Errorf("ctrl+w: %q", input())
	}
	press(m, "a n s i home right x")
	if input() != "txheme ansi" || m.b.ed.PromptCursor() != 2 {
		t.Errorf("cursor editing: %q at %d", input(), m.b.ed.PromptCursor())
	}
	press(m, "ctrl+k esc")
	// History: the last command line comes back with up.
	cmdline(m, "theme ansi")
	cmdline(m, "theme tokyonight")
	press(m, ": up")
	if input() != "theme tokyonight" {
		t.Errorf("up: %q", input())
	}
	press(m, "up")
	if input() != "theme ansi" {
		t.Errorf("up twice: %q", input())
	}
	press(m, "down down")
	if input() != "" {
		t.Errorf("back to the draft: %q", input())
	}
	press(m, "esc")
	// ctrl+r inserts a register.
	m.b.ed.SetRegister("a", []string{"ansi"})
	press(m, ": t h e m e space ctrl+r a")
	if input() != "theme ansi" {
		t.Errorf("ctrl+r: %q", input())
	}
	press(m, "esc")
}

// The clipboard commands yank to and paste from the system clipboard, or
// the primary selection with primary-.
func TestClipboardCommands(t *testing.T) {
	clip := &memClipboard{}
	dir := writeFiles(t, map[string]string{"a.txt": "one two\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Clipboard: clip})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 10)
	txt := func() string { return m.b.ed.Text().String() }
	press(m, "w") // selects "one "
	cmdline(m, "clipboard-yank")
	if clip.text != "one " || clip.primary != "" {
		t.Fatalf("clipboard %q, primary %q", clip.text, clip.primary)
	}
	press(m, "w") // selects "two"
	cmdline(m, "primary-clipboard-yank")
	if clip.primary != "two" {
		t.Errorf("primary %q", clip.primary)
	}
	cmdline(m, "clipboard-paste-after")
	if txt() != "one twoone \n" {
		t.Errorf("paste after: %q", txt())
	}
	clip.text = "X"
	press(m, "g h")
	cmdline(m, "clipboard-paste-before")
	if !strings.HasPrefix(txt(), "Xone ") {
		t.Errorf("paste before: %q", txt())
	}
	press(m, "%")
	cmdline(m, "primary-clipboard-paste-replace")
	if txt() != "two" {
		t.Errorf("replace with the primary: %q", txt())
	}
	// Joined: the selections with a separator.
	if err := m.b.ed.ApplyEdits([]text.Edit{{From: 0, To: m.b.ed.Text().Len(), Text: "a b c\n"}}); err != nil {
		t.Fatal(err)
	}
	press(m, "% s "+keysOfText("[abc]")+" enter")
	cmdline(m, "clipboard-yank-join ,")
	if clip.text != "a,b,c" {
		t.Errorf("joined %q", clip.text)
	}
	cmdline(m, "show-clipboard-provider")
	if m.message != "*app.memClipboard" {
		t.Errorf("provider %q", m.message)
	}
	if got := clipboardName(&commandClipboard{copy: []string{"pbcopy"}, paste: []string{"pbpaste"}}); got != "pbcopy+pbpaste" {
		t.Errorf("command clipboard named %q", got)
	}
	if got := clipboardName(nil); got != "none" {
		t.Errorf("no clipboard named %q", got)
	}
}

// Every command a key runs can be typed, too; a mistyped one suggests
// the nearest of all.
func TestTypedKeyCommands(t *testing.T) {
	m := sized(New("a.txt", "one\ntwo\n", Options{}), 40, 8)
	d := drive(t, m)
	d.press(": " + keysOfText("select-all") + " enter")
	if r := m.b.ed.Selection().PrimaryRange(); r.From() != 0 || r.To() != m.b.ed.Text().Len() {
		t.Errorf("selected %v", r)
	}
	d.press(": " + keysOfText("collapse-selection") + " enter")
	d.press(": " + keysOfText("goto-last-lin") + " enter")
	if !m.isError || !strings.Contains(m.message, "did you mean goto-last-line?") {
		t.Errorf("message %q", m.message)
	}
}

// Spaces before the command name do not crash completion, and the
// command still runs.
func TestCommandLineLeadingSpace(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 10)
	d := drive(t, m)
	if start, got := m.completeCommandLine(":", "  "); start != 2 || len(got) == 0 {
		t.Errorf("completing spaces: %d %d names", start, len(got))
	}
	d.press("i x esc : space space")
	d.press(keysOfText("w"))
	d.press("enter")
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "xone\n" || m.isError {
		t.Errorf("wrote %q, message %q", data, m.message)
	}
}

// Commands given a bad argument say what they take.
func TestCommandArgumentMessages(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\n"})
	for in, want := range map[string]string{
		":indent-style q": `indent style "q" is neither tabs nor a number of spaces from 1 to 16`,
		":read nope.txt":  "nope.txt does not exist",
		":read .":         "is not a file",
		":replace ( x":    `invalid regex "(": missing closing )`,
	} {
		m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		sized(m, 60, 10)
		d := drive(t, m)
		d.press(keysOfText(in))
		d.press("enter")
		if !m.isError || !strings.Contains(m.message, want) {
			t.Errorf("%s: message %q, want %q", in, m.message, want)
		}
	}
}

// Path completion reads a folder once while a name is typed in it, and
// again once the listing is older than listDirFor.
func TestCompleteFilesReadsAFolderOnce(t *testing.T) {
	dir := writeFiles(t, map[string]string{"alpha": ""})
	m := sized(New("t.txt", "x\n", Options{}), 80, 10)
	press(m, ": "+keysOfText("o "+dir+"/a"))
	os.WriteFile(filepath.Join(dir, "also"), nil, 0o644)
	press(m, "l")
	if _, got := m.completeCommandLine(":", "o "+dir+"/al"); !slices.Equal(got, []string{dir + "/alpha"}) {
		t.Errorf("read again within the window: %q", got)
	}
	m.listing.at = m.listing.at.Add(-listDirFor - time.Second)
	if _, got := m.completeCommandLine(":", "o "+dir+"/al"); !slices.Equal(got, []string{dir + "/alpha", dir + "/also"}) {
		t.Errorf("after the window: %q", got)
	}
}

// Keys for commands that need arguments open the command line with the
// command typed; :prompt does the same from the command line or a key
// of a config, completing command names.
func TestPromptForArguments(t *testing.T) {
	m := sized(New("a.txt", "one\n", Options{}), 80, 12)
	input := func() string {
		_, in, open := m.b.ed.Prompt()
		if !open {
			return "(closed)"
		}
		return in
	}
	for keys, want := range map[string]string{"space x t": "terminal ", "space x x": "run ", "space x !": "run-shell-command ", "space i i": "agent "} {
		press(m, keys)
		if got := input(); got != want {
			t.Errorf("%s: command line %q, want %q", keys, got, want)
		}
		press(m, "esc")
	}
	press(m, ": "+keysOfText("prompt terminal")+" enter")
	if got := input(); got != "terminal " {
		t.Errorf(":prompt terminal: command line %q", got)
	}
	press(m, "esc")
	press(m, ": "+keysOfText("prompt termi")+" tab")
	if got := input(); got != "prompt terminal" {
		t.Errorf("completing :prompt's command: %q", got)
	}
}
