# hang: requirements and design

Status: draft for discussion, 2026-12-29. Nothing is implemented.

hang is a modal terminal editor. It moves like Helix, can be reshaped through its configuration, and ships with the tooling people expect from a modern editor.

**The editor is written in Go. Configuration and plugins are one Zirric project** in a fixed folder, with a `Cavefile`. Go does everything that needs speed, threads or the operating system. Zirric decides what keys do, what the editor looks like and how it is extended.

```zirric
mod user.config

import hang
import surround

fn configure(config: hang.Config) -> hang.Config {
	const themed = hang.theme(config, "gruvbox")
	return hang.bind(themed, "normal", "space s", surround.parens)
}
```

Statements marked **measured** or **checked** were tried on this machine: Zirric's `ZE-026-tui` branch, Go 1.27.5. Library versions are as of 2026-12-29.

## 1. Requirements

### Must have for 1.0

| # | Requirement |
| --- | --- |
| R1 | Modal editing with multiple selections. Modes are data, so the config can add, change or replace them. |
| R2 | Helix movements and selections (section 5). The key engine also supports Vim's operator-then-motion order, so a Vim-like preset can be written later without changing it. |
| R3 | Nested, configurable submaps, with a popup listing the next keys. |
| R4 | Plugins written in Zirric that add commands, motions, modes, keys, UI and reactions to events. |
| R5 | **The complete client side of LSP 3.18** (section 7). |
| R6 | Syntax highlighting from LSP semantic tokens, with a pure Go highlighter for files without a server. No cgo (section 8). |
| R7 | Pickers for files, buffers, symbols, diagnostics, commands, workspace text and git changes. |
| R8 | Splits, undo tree, registers, macros, repeat, regex search and replace, system clipboard, `.editorconfig`, git change markers, reloading files changed on disk. |
| R9 | Works with no config at all, including language definitions for common languages. |
| R10 | Editing behavior and plugins can be tested without a terminal. |

### Quality targets

| Target | Value |
| --- | --- |
| Key press to frame written | under 8 ms for a 100,000-line file |
| Start to first frame | under 150 ms with a config, under 50 ms without |
| Unsaved work | never lost to a plugin error, a dead language server or a crash |
| Broken config | hang starts with the default setup and shows the error |
| Stuck plugin | typing still works |

### Later

Agent support (section 10), DAP debugging (shares most of the LSP machinery), sessions (a first part is built: opening a file puts the cursor where it was when the buffer was closed or hang quit, as Vim's `'"` mark; Helix has none. Line and byte column per absolute path, the 1,000 most recently used, in `positions.json` in the state folder, `Options.StateDir`; at exit the positions are merged with the file, so two hangs keep each other's. Open files are restored on request: at exit the files open, in buffer order, and the shown one are kept per working directory in `sessions.json` beside the positions, the 100 most recent directories; `hang --restore` (`-r`) or `:session-restore` opens them again, skipping deleted ones and replacing the empty scratch buffer hang starts with. The window layout comes back too: the split tree with each window's file and size and the focused window (a window on a buffer without a file shows the shown file instead); restoring while working replaces the windows, leaving their buffers open. Buffers without a file are not kept, nor is each window's own cursor, which comes from the file's remembered position), tree-sitter builds for selected platforms (section 8), a Vim-like preset.

TODO:

- License hang under MPL-2.0 (the user's choice, for later): a LICENSE file with its text, and the README and manual saying so.
- Terminals on Windows (ConPTY).
- Built-in defaults for the language servers langserver.org lists. Done: Lithia, then a first batch with Helix's commands (bash, clojure, C#, Dart, Docker, Elixir, Elm, Erlang, Gleam, Haskell, Java, JSON, Kotlin, LaTeX, Lua, Markdown, OCaml, Zig, YAML, Terraform, Ruby, Scala, Swift, CSS, HTML, TOML). One server per kind of file, enforced by a test, so two defaults never compete (pick another in the config with `hang.serve`/`hang.unserve`); servers with a canonical formatter (Dart, Gleam, Zig) format on write. Root markers may be patterns (`*.csproj`). Second batch: Nix (nil), PureScript, F#, D, Crystal, Perl, PHP (intelephense, as Helix), Vala, V, Standard ML, Fennel, Jsonnet, Ada, GLSL, Odin. Left out on purpose: Julia, R and Racket, whose servers are packages their interpreter runs (`julia` being installed says nothing about LanguageServer.jl, so hang would start a server that keeps failing); Helm, whose server is for YAML files in chart folders, which hang tells from other YAML by name only. Third batch, with commands from each server's README: SystemVerilog (svls; `.v` stays V's), VimScript, GraphQL (`graphql-lsp server -m stream`), Nextflow. Not built in until their own docs state a start command: XML (LemMinX), Rego (Regal), reStructuredText (Esbonio), Veryl, Robot Framework, Gherkin; nor the archived, proprietary, VS Code-only or second-per-language servers langserver.org lists, nor Snyk and SonarLint, which serve every file and send code to a service.
- Tree views: hierarchical results shown as a tree you expand step by step. Done: the picker's `Tree` mode (items in tree order with a depth; `right` opens, `left` closes or goes to the parent; a query searches all items as a flat ranked list) and `space s` using it for nested document symbols, opened at the innermost symbol around the cursor (`Reveal`). Call and type hierarchies are trees too: entries are `Lazy`, `right` returns `Expand`, the app asks the same question about that entry (`hierarchyStep`) and `AddChildren` puts the answer under it (no answer makes it a leaf). Panels (API 0.15.0): `hang.Panel(title, text)` shows text in a read-only scratch buffer titled `[title]`, found again by that title, so a plugin updates its pane instead of stacking new ones; it opens below the focused window the way `:run`'s output does, keeps the focus, and is never marked modified. Styled panels (colors, clickable lines) are not built. Plugin modes (API 0.14.0): keys bound in a mode hang does not have make it (`editor.PluginMode`: motions select as in normal mode, counts and registers work, unbound keys do nothing, `esc` is `leave_mode`), so no separate declaration is needed; `hang.Enter(mode)` pushes it on the mode stack, while entering a built-in mode replaces the stack. Kakoune's user modes and Helix's sticky submaps are the models; a mode differs from a sticky submap in showing its name and keeping counts and registers. The cost: a typo in a mode name makes a mode nothing enters instead of an error; `hang.normal` and the other constants avoid it for the built-in ones. Events (API 0.11.0): `hang.On(event, run)` is a fourth kind of `hang.Bind`, so configs add hooks with `hang.bindAll` and `hang.Config` keeps its fields. Events so far: `open` (`hang.opened`: the first time a file's buffer is shown, so files replace-all opens in the background wait until they are looked at) and `save` (`hang.saved`: after a successful write). Events are queued where they happen and the hooks run at the end of `Update`, each on its event's buffer (`m.on`), as a key's plugin would, slow ones included; events that hooks cause are not queued, so a save hook that writes cannot loop. Neovim's autocommands and Helix's (planned) events are the models; more events (mode changes, buffer closes, focus) can be added when a plugin needs them. Plugins get trees too (API 0.10.0): the `hang.Pick(title, choices)` effect opens a picker of `hang.Choice(label, depth, run)`, a tree when any depth is above 0, and choosing one calls its `run` as a key binding's function is called (so the plugin's answer applies to the buffer shown then); `hang.choose(label, line)` makes a choice that runs a `:` line. Choices are known up front: no lazy children for plugins yet.
- rust-analyzer's `debugSingle` and `debugRunnable` lenses, once hang can drive a debugger (DAP).

### Not planned

- Vimscript, Lua or existing Neovim plugins.
- Full Vim compatibility, including Vim's ex commands. hang has Helix-style `:` commands instead.
- A GUI, remote editing or collaborative editing.
- Notebook editing. This is the one part of LSP left out (section 7).

## 2. Architecture

```
cmd/hang                     flags, finding the config, startup
internal/
  app       Bubble Tea program: model, Update, View; owns everything below
  text      rope, selections, changes, undo tree                    (pure)
  keys      modes, submaps, key resolution, counts, registers, macros (pure)
  editor    buffers, windows, commands, events, effects              (pure)
  ui        layout, gutters, popups, pickers, status line
  syntax    highlighting providers: Chroma, semantic tokens, later tree-sitter
  lsp       LSP client: one connection per server, document sync, features
  jsonrpc   shared with DAP, MCP and ACP
  vcs       git change markers and blame
  config    loads the Zirric project, runs plugins, converts values
  files     reading, safe saving, watching, .editorconfig
zirric/     the `hang` Zirric module that configs import (section 6)
```

**One rule for concurrency:** all state belongs to the Bubble Tea `Update` goroutine. Language servers, highlighting, file watching, search and the Zirric VM run on goroutines of their own. They report back by sending messages with `Program.Send`. Each message carries the document version it was computed for. When the document has changed since, the result is moved through the later changes or dropped.

`text`, `keys` and `editor` do no I/O, so their tests need neither a terminal nor goroutines.

## 3. Libraries

| Need | Library | Notes |
| --- | --- | --- |
| Program loop, input, rendering | `charm.land/bubbletea/v2` v2.4.2 | Cell-diffing renderer. **Checked:** real cursor position and shape (`CursorBlock`, `CursorBar`, `CursorUnderline`), kitty keyboard support, mouse, bracketed paste, focus events, OSC 52 clipboard, background color query, `ExecProcess` and `Suspend`. |
| Styling, layering popups | `charm.land/lipgloss/v2` v2.1.2 | `NewCanvas`, `NewLayer` and `NewCompositor` place popups over the text. |
| Small widgets | `charm.land/bubbles/v2` v2.2.2 | Only `textinput` (prompt line) and `spinner`. Text areas, viewports and lists don't fit a code editor. |
| Markdown in hover and docs | `charm.land/glamour/v2` v2.2.0 | |
| Text width and graphemes | `github.com/clipperhouse/displaywidth`, `uax29` | Already used by Lip Gloss. |
| LSP types and dispatch | `typefox.dev/lsp` v0.2.0 | gopls' generated protocol, from the official 3.18.1 meta-model, BSD license. **Checked:** all 69 client-to-server and 20 server-to-client messages. Pre-1.0, so pinned, with its generator kept as a fallback. |
| Highlighting without a server | `github.com/alecthomas/chroma/v2` v2.27.0 | Pure Go, regex-based lexers. **Checked:** about 280 languages and no cgo. |
| Later: syntax trees | `github.com/tree-sitter/go-tree-sitter` v0.24.0 | Official bindings, cgo only. Optional builds (section 8). |
| File watching | `github.com/fsnotify/fsnotify` v1.10.1 | |
| Fuzzy matching | the fzf v2 algorithm, vendored (MIT) | Ranks better than simple subsequence matchers. |
| Regex | Go `regexp` | RE2 syntax: no backreferences or lookaround. |
| Plugins | Zirric `pkg/orchestra`, `pkg/compiler`, `pkg/vm`, `pkg/runtime` | No stability promise yet. Pinned (section 6). |
| Later: agents | `github.com/coder/acp-go-sdk` v0.20.0, `github.com/modelcontextprotocol/go-sdk` v1.9.1 | |

Text, keys, LSP orchestration and the rope are written in hang. No Go editor library offers a usable core for them.

## 4. Text and rendering

| Concept | Design |
| --- | --- |
| `Text` | Immutable B-tree rope with chunks of about 1 KiB. Nodes count bytes, code points, UTF-16 units and line breaks, so converting between positions costs O(log n). |
| `Selection` | One or more ranges with anchor and head, as byte offsets. Never empty. |
| `Change` | A list of replacements. It can be applied, inverted, composed, and used to move positions. |
| Undo | A tree of revisions. Each keeps its `Text` (shared structure keeps this cheap) and the `Change` that led to it. |

Every edit is a `Change`: typing, plugins, formatting, LSP edits, agents. Undo, highlighting, LSP `didChange` and every stored position are updated from this one place.

`View` draws only the visible lines into a `lipgloss` canvas: text, then highlights, diagnostics, inlay hints and selections, then popups as layers. Bubble Tea's renderer writes only the cells that changed. Cursors are drawn as styled cells, and the terminal's real cursor sits on the main selection so input methods work.

## 5. Modes, keys and movements

hang ships Helix's way of editing: select first, then act (`w d`). The engine is still built so that Vim's order (`d w`) needs no changes to it later. One rule covers both, and it held in the earlier Zirric spike:

> A motion says where. The mode says what that means.

| Mode | What a motion does | Ships in 1.0 |
| --- | --- | --- |
| Helix normal | selects what it crossed | yes |
| Helix select | extends the selection | yes |
| Vim normal | moves the caret | engine test only |
| Vim operator-pending | leaves the mode and applies the operator to what it crossed | engine test only |

The engine is Go. Modes are declared in Zirric, and their behavior on a motion is one of the four above or a Zirric function. A small Vim-style test preset keeps the engine honest without being shipped.

### Helix coverage

The default keymap follows Helix's. Without tree-sitter, the movements that need a syntax tree use LSP instead.

| Group | Keys | Source |
| --- | --- | --- |
| Characters, words, lines | `h j k l`, `w b e`, `W B E`, `x X`, `f t F T`, `alt+.`, `home end`, `ctrl+u ctrl+d` | text |
| Goto | `g` submap: `g e`, `g h`, `g l`, `g s`, `g t c b`, `g .` | text |
| Goto from LSP | `g d`, `g D`, `g y`, `g i`, `g r` | LSP |
| Selections | `s`, `S`, `alt+s`, `K`, `alt+K`, `;`, `alt+;`, `,`, `alt+,`, `C`, `alt+C`, `( )`, `alt+( alt+)`, `_`, `%`, `&` | text |
| Search | `/`, `?`, `n N`, `*`, `alt+*` | text |
| Match | `m m`, `m s`, `m r`, `m d`, `m i`, `m a` | text |
| Text objects | `m i` / `m a` with `w W p ( [ { " ' <` | text |
| Text objects from LSP | `m i f`, `m a f`, `m i t`, `m a t` (function, type) | LSP document symbols |
| Unimpaired | `[ d`, `] d`, `[ D`, `] D`, `[ g`, `] g`, `[ f`, `] f`, `[ t`, `] t` | diagnostics, git, LSP symbols |
| Tree selections | `alt+o`, `alt+i` (also `alt+up`, `alt+down`) | LSP `selectionRange` |
| Editing | `i a I A o O`, `c`, `d`, `r`, `R`, `~`, `` ` ``, `` alt+` ``, `> <`, `J`, `ctrl+a ctrl+x`, `y p P`, `u U`, `alt+u alt+U`, `.` | text |
| Registers, macros | `"`, `Q`, `q` | text |
| View and space modes | `z`, `Z`, `space` submaps | text, pickers, LSP |

**Built:** `m m` (plain text bracket matching), and `m i` / `m a` with `w`, `W`, `p` and any pair character, following Helix's plain text algorithms, checked with the oracle (including Helix's paragraph quirk on blank lines). `m s` (also with enter for line breaks), `m r` and `m d` with counts and Helix's error messages. `m` stands for the closest bracket pair (`m i m`, `m a m`, `m r m`, `m d m`), with Helix's plain text search; pair objects keep the selection's direction, and the curly quotes ‘’ and “” pair as in Helix.

**Built:** `alt+o`/`alt+up` grow every selection to the smallest server selection range that strictly contains it (`textDocument/selectionRange`); without a server they grow through the nearest bracket or quote pair (inside, then around), the line and the whole text. Helix does nothing there without tree-sitter; hang's fallback is deliberate. `alt+i`/`alt+down` go back while the selection still contains the remembered one, as Helix's `shrink_selection`; shrinking to a first child needs a tree.

**Built:** `m i f`, `m a f`, `m i t`, `m a t` and `] f`, `[ f`, `] t`, `[ t` from document symbols (methods, constructors and functions; classes, enums, interfaces and structs), asked for after edits and moved with edits until the answer. Around is the symbol's range; inside is its first `{ … }` after the name, else its lines after the first.

**Missing until tree-sitter exists:** `alt+n` and `alt+p` (next and previous sibling node), `m i a` / `m a a` (argument), `m i c` / `m a c` (comment) and `m i T` / `m a T` (test). They are listed in `:keys` as unavailable rather than silently doing nothing.

- **Keys** are written with Bubble Tea's key names, separated by spaces: `"space g s"`, `"ctrl+w v"`.
- **Submaps** can be merged, replaced, shared between modes and made sticky. The popup takes the names from the bindings.
- **Conflicts** are errors. Binding `g` to a command when `g` is a submap fails at load, unless `hang.rebind` is used.
- **Timeouts** per submap allow `j k` to leave insert mode. **Built**, simpler than per submap: in insert mode, keys of a sequence that type text and lead nowhere are typed, and the last key is taken on its own (`j x` types `jx`, `j j k` types `j` and leaves); a sequence still waiting after the `key-timeout` option (1000 ms, as Vim's `timeoutlen`; 0 never) is typed too. Before, `j` followed by another key lost both. Other modes never time out: their menus wait, as in Helix, which has no timeouts and no way to bind `j k` in insert mode usefully.
- **Counts, registers, macros and repeat** belong to the engine, so plugin commands get them for free.
- **Motions** report whether they are linewise or include their last character. Vim needs both.

## 6. Configuration and plugins

### Where the config lives

`$XDG_CONFIG_HOME/hang/`, by default `~/.config/hang/`. This folder is one Zirric package with a `Cavefile`. Plugins are subfolders, or other packages listed in the `Cavefile` through `@cave.Local` or `@cave.Git`. hang calls the package's `configure` function once at startup.

`hang config init` creates the folder. Its `Cavefile` lists the `hang` API as a dependency, so `zirric test`, `zirric fmt` and the language server work on the config:

```zirric
mod user.config

import cave

@cave.Package()
data Config {
	@cave.Git("https://code.knabel.dev/zirric-lang/hang-api")
	@cave.Version("v1.0.0")
	hang
}
```

The API is its own Git repository, `hang-api`, tagged with the same versions as hang. Its root module declares `const version`. At load, hang compares that version with its own and refuses a different major version, naming the tag to put in the `Cavefile`. A newer minor version of hang still loads an older API.

The field must be called `hang`, because the dependency's field name is the import path, and plugins import `hang`.

### The API

The `hang` module is plain Zirric with no `extern` declarations. Go supplies what plugins may read as function fields, the way Zirric's `os` hands out `fs.FileSystem`. Commands answer with effects as values.

```zirric
mod hang

const version = "0.2.0"

// A selection as byte offsets. (`Range` is taken by the prelude.)
data Span { anchor: Int, head: Int }

// What a command may read. hang fills in the functions; a test passes its own.
data Context {
	selections: fn() -> [Span]
	text: fn(Span) -> String
	mode: String
	count: Int
	register: String
	path: String
}

// What a command may ask for.
union Effect {
	data Edit { changes: [Change] }
	data Select { spans: [Span] }
	data Notify { message: String }
	data Run { command: String }
	// built since: Pick, Spawn, Request, Panel, Enter
}

// What keys do.
union Bind {
	data Binding { mode: String, keys: String, help: String, run: fn(Context) -> [Effect] }
	data Command { mode: String, keys: String, command: String }
	data Unbind { mode: String, keys: String }
}

// A language server and the files it serves.
data LanguageServer {
	name: String
	command: [String]
	files: Dict         // [".go": "go"]: extension or file name to language id
	rootMarkers: [String]
	autoFormat: Bool
	settings: Dict      // initialization options and workspace/configuration
}

data Theme { name: String, colors: Dict }
data Config { bindings: [Bind], servers: [LanguageServer], theme: Theme, options: Dict }
```

`configure` gets the built-in servers in `config.servers` and may change one with `hang.settings(config, "gopls", ["staticcheck": true])` (or in place in a loop, as before 0.7.0), add or replace one by name with `hang.serve`, or drop one with `hang.unserve`. Settings take strings, numbers, booleans, lists and string-keyed dicts. `:config-reload` sends changed settings to running servers (other changes apply to servers started afterwards); `:lsp-restart` restarts the shown buffer's. `hang.theme(config, "ansi")` starts from a built-in theme and `hang.color(config, "blue", "#7aa2f7")` changes one of its roles (fg, fgDim, muted, subtle, surface, statusBg, selection, menuSelected, cursor, secondary, onAccent, blue, cyan, teal, sky, green, orange, yellow, red, magenta, pink, info, hint); a theme with changed colors is called `config` for `:theme`. The config's theme wins over `HANG_THEME`. Adding `theme` to Config made the API 0.3.0. `hang.set(config, "scrolloff", 5)` sets an option by its `:set` name (soft-wrap.enable, cursor-blink, mouse, lsp.display-inlay-hints, scrolloff, text-width; indent-style is a buffer's and only `:set` changes it); unknown names and bad values are config errors. Adding `options` made it 0.4.0; the mode constants `hang.normal`, `hang.insert` and `hang.select` made it 0.5.0 (a mode stays a string, so plugins can use modes of their own). `hang.bindAll(config, [...])` and `hang.setAll(config, [...])` add a list of bindings and a dict of options in one step, so a config is a few named steps instead of nested `bind` calls (0.6.0); the template uses them. `hang.server(name, command, files)` builds a server with the usual defaults (root marker `.git`, no format on write, no settings), and `hang.settings(config, name, [...])` and `hang.autoFormat(config, name, on)` change a named server without a loop; naming no server panics, which hang shows as a config error (0.7.0). `:set`, `:get` and `:toggle` use the same option table (`internal/app/options.go`); `:reflow` wraps at text-width, and scrolloff (default 3) replaces the fixed margin.

`Command` binds keys to a built-in command by name, so pressing them never calls into Zirric. Helpers such as `hang.bind` and `hang.replaceEach` are plain Zirric in the same module.

**Built (M3):** the module lives in hang's `zirric/` folder and is embedded into the binary. hang compiles every config against its embedded copy with a read-only resolver, so loading never touches the network; the `hang` dependency in the config's `Cavefile` serves `zirric test`, `zirric fmt` and the language server, and its major version is checked at load. Publishing the folder as the `hang-api` repository is still to do.

**Checked** with a Go host against an unmodified Zirric:

| Check | Result |
| --- | --- |
| Loading and compiling a config | about 60 ms |
| Calling a plugin command from Go | 0.4 to 9 µs |
| A plugin that panics | the panic arrives as a Go error with file and line, and the next call works |
| A typo in the config | reported with file and line before anything runs |
| A plugin as a folder, or as a separate package in the `Cavefile` | both work |
| Testing a config and its plugins | works with the normal `zirric test` |
| A plugin stuck in an endless loop | **cannot be stopped from Go** |

### Running plugins

Plugins have full rights, as in Neovim. They may import `os`, read and write files and start processes, and hang does not ask for permission. Two rules keep the editor working:

- **Never take the terminal.** A plugin that calls `os.terminal()` or writes to standard output breaks the screen. Plugins show things through effects such as `Notify`, `Pick` and panels.
- **Long work is an effect.** Waiting for a process or the network inside a command holds up every other plugin, because one VM runs one call at a time. `hang.Spawn` and `hang.Request` run the work in Go and deliver the answer as an event. **Built (API 0.12.0):** `hang.Spawn(command, input, done)` runs a program (no shell; `["sh", "-c", ...]` for one) in the workspace's folder with `input` on stdin, and calls `done(ctx, output)` on the buffer that spawned it, with a fresh context, once it exits; `hang.Output` has the exit code (-1 when it could not start, the reason in `stderr`), `stdout` and `stderr`. The answer is dropped when the config was reloaded or the buffer closed. Spawned programs and requests run under a context of the loaded config, cancelled by `:config-reload` and by closing hang, so nothing they started outlives them: on Unix each program runs in a process group of its own and the whole group is killed, so `go test`'s test binaries and a shell's background jobs stop too (on Windows only the program itself). No timeout yet. **Built (API 0.13.0):** `hang.Request(method, url, headers, body, done)` sends an HTTP request with Go's client (a minute's timeout, at most 16 MiB of body read) and calls `done(ctx, response)` the same way; `hang.Response` has `status` (0 when there was no answer), `headers` by lowercase name (several values joined with ", "), `body` and `error`. Both answers share one message (`answered`) and the second argument of a plugin call (`Snapshot.Answer`).

How hang stays responsive:

- The Zirric VM runs on its own goroutine. Calls go through a queue.
- Bindings, modes, submaps and language definitions are converted to Go values at load. Pressing a key only calls into Zirric when the bound command is written in Zirric.
- `Update` waits up to 50 ms for a plugin command. After that it keeps going, marks the plugin as busy and drops its answer if the buffer has changed in the meantime. A stuck plugin cannot freeze typing. It can only be stopped by restarting hang until Zirric supports cancellation.
- `:config-reload` builds a new VM, which takes about 60 ms. Plugin state is lost.

### What Zirric should change

| Change | Why | Urgency |
| --- | --- | --- |
| Cancelling a running call, or a step limit | Stop stuck plugins | before 1.0 |
| A small, stable embedding package | hang uses five internal packages today | before 1.0 |
| Resolve dependency aliases from the `Cavefile`'s base | Plugin packages without a root source file can't be imported | soon; workaround exists |
| Match extern plugin modules by exact name | Plugin binding matches by suffix, so a user module ending in `.hang` would collide | soon |
| Install transitive dependencies | A config must list what its plugins need | later |
| Semantic tokens in `zirric lsp` | Zirric files only get Chroma colors otherwise | soon |

## 7. LSP

**Goal: the complete client side of LSP 3.18.** hang advertises a capability only when it does what the capability promises. Every server-to-client message is handled. Every client-to-server message is sent when a server supports it, with one exception: notebooks.

### Connection and lifecycle

- One `lsp.Client` per server process, on top of `golang.org/x/exp/jsonrpc2` through `typefox.dev/lsp`. Requests carry a context. Cancelling one sends `$/cancelRequest`.
- Servers start when the first matching file opens, in the root the language definition finds. Several servers can serve one file, with an order of preference per feature.
- `initialize` negotiates UTF-8 positions first and falls back to UTF-16. The rope converts both in O(log n). `initialized` follows before any document opens.
- `shutdown` and `exit` on quit. A crashed server restarts with growing delays. Its documents are reopened and editing is never blocked.

> **Built (M5, first step):** `internal/lsp` starts servers (built-in defaults for gopls, `zirric lsp`, rust-analyzer, typescript-language-server, pyright and clangd, used when installed), negotiates UTF-8 or UTF-16 positions, and sends `didOpen`, incremental or full `didChange`, `didSave` and `didClose` from a serial queue, so typing never waits on a server. Diagnostics are read in the text of the document version they were computed for and moved through later edits; they show as gutter signs, curly underlines, counts in the status line and the message under the cursor, and `] d`, `[ d`, `] D`, `[ D` jump between them. A crashed server restarts after 1, 2, 4, 8 and 16 seconds and gets its documents again; `:lsp-restart` and `:lsp-info`; servers shut down on quit. Tested against a fake server that the test binary runs as a real process, and against gopls (`HANG_TEST_GOPLS=1`). Requests: `space k` hover (a box by the cursor, markdown rendered), `g d`, `g D`, `g y`, `g i` and `g r` for definition, declaration, type definition, implementation and references, with location links. One location is jumped to with the cursor at its start, several open a picker (`path:line:col` and the line's text). Not yet: partial results. Completion: the menu opens on the server's trigger characters, on a word of two characters, or with `ctrl+x`; it is filtered with the picker's fuzzy ranking (server sort order on ties) and re-asked while the server says the list is incomplete. `tab`/`ctrl+n` and `shift+tab`/`ctrl+p` select, `enter` accepts a selected item (else closes the menu and makes a new line), `esc` closes the menu and leaves insert mode, as Helix's (its popup ignores esc), `ctrl+c` only closes it. Accepting applies the item's text edit (or insert/replace edit, or the list's default range) or its text in place of the typed word, at every cursor that typed the same word, plus additional edits, all mapped from the version the server answered for. Snippets are expanded to plain text with the cursor at the end of the first tabstop. Not yet: Helix's preview of the selected item, tabstop jumping, `completionItem/resolve` and documentation beside the menu (all added later). Formatting: `:format` (`:fmt`) formats the document, `=` the selections (range formatting), with the buffer's indent as options; formatting is one undo step and is dropped if the text changed meanwhile. Servers with `AutoFormat` (gopls, zirric, rust-analyzer by default) format before `:w`, `:wq`, `:wa` and `:wqa`; the write waits for the answer, other buffers are written at once. Signature help: in insert mode the server's trigger characters (`(`) open it above the cursor, with the active parameter marked and the first paragraph of its documentation; while shown it is asked again on every change (retrigger characters, content changes) and closes when the server has no call to describe or insert mode ends. Workspace edits: text edits (checked against the document version the server names) go into buffers, opening files that are not open yet, to be saved with `:wa`; create, rename and delete happen on disk (an open buffer follows a rename). Servers may send them with `workspace/applyEdit`, which waits for hang to apply them. `space r` renames (prepareRename gives the range and placeholder for the prompt), `space a` lists code actions for the primary selection with the diagnostics that touch it, sent at their current place: quick fixes first, preferred ones first, disabled ones last with the reason; choosing one resolves its edit if the server sends it lazily, applies it, then runs its command. Pickers: `space s` document symbols (nested ones with their parent as container), `space S` workspace symbols (asked again as the query changes, then filtered), `space d` the buffer's diagnostics and `space D` those of all buffers and of files the server reported on that are not open. Each jumps to its place, opening the file if needed. Semantic tokens: the shown buffer's tokens are asked for after each change (one request at a time, again on `workspace/semanticTokens/refresh`), moved through edits until the answer arrives, and drawn over the lexer's colors; standard token types map to hang's classes, read-only variables count as constants. Servers get settings (`ServerConfig.Settings`) as initialization options and in answers to `workspace/configuration`; gopls gets `semanticTokens: true`, which it needs to send any. Jump list: each window keeps one, across the buffers it shows (Helix's per-view list, 30 entries). `gg`, `ge`, `G` with a count, searches and `n`/`N`, `ctrl+s`, switching buffers and LSP jumps record the place before them; `ctrl+o` records the current place when leaving the newest entry and goes back, `ctrl+i`/`tab` forward; a new jump drops the entries ahead; entries move through later edits. Checked against Helix with the oracle, like `C` and `alt+C` (copy the selection to the next or previous line), which were missing. Work done progress (`window/workDoneProgress/create`, `$/progress`) shows as "server: title message N%" in the bottom row while nothing else is there; `window/showDocument` shows a file with the server's selection, and opens only http(s) URIs externally, with the system's opener. A server's question with actions (`window/showMessageRequest`) opens a picker of them titled with the message; the chosen action is the answer, `esc` answers with none. Questions wait for an open picker to close and show one at a time; those of a server that ends are dropped. Writing a new file first asks `workspace/willCreateFiles` and applies the edits; `:delete`/`:rm` (`!` discards unsaved changes) asks `workspace/willDeleteFiles`, deletes the shown buffer's file, closes the buffer and sends didDelete. The workspace diagnostics picker (`space D`) pulls `workspace/diagnostic` from every server that offers it, passing the result ids of the last reports; files that are not open show up, and unchanged reports keep their diagnostics. Semantic tokens use `semanticTokens/full/delta` when the server offers it: the client keeps each document's last tokens and result id, splices the edits in, and falls back to a full request after an error, a reopen or a close. Hover and completion documentation render the markdown servers send: fenced code highlighted by its language (Chroma), headings, bold, italic, inline code, links, lists, quotes and rules, with paragraphs rewrapped to the popup. Completion commit characters (the item's, else the list's `itemDefaults`, else the server's `allCommitCharacters`) accept the item picked in the menu and are then typed; without a picked item they are only typed. Colors the server finds (`textDocument/documentColor`) get a swatch `■` in their color before them, as in Helix 25.07; swatches follow edits, count for horizontal scrolling and show whether or not inlay hints do. Typing one of the server's on-type triggers in insert mode asks `textDocument/onTypeFormatting`; its edits join the insert's undo step, and are dropped when more was typed meanwhile. Linked editing: entering insert mode asks `textDocument/linkedEditingRange` at the cursor; while typing inside one range, its text is copied into the others in the same undo step, until the cursor leaves them, the text stops matching the server's word pattern, or insert mode ends. Call and type hierarchy: `:incoming-calls`, `:outgoing-calls`, `:supertypes` and `:subtypes` prepare the item at the cursor and list the answer in a location picker (callers at their calls, callees and types at their names). Code lenses (`textDocument/codeLens`, resolved with `codeLens/resolve`) are drawn dimmed after their line, follow edits, are asked again after each change or `workspace/codeLens/refresh`, and `space L` runs the one on the cursor line (a picker when there are several) with `workspace/executeCommand`. `g f` (goto_file) opens what each selection names, as Helix: a one-character selection the path around it, a longer one its text; paths are relative to the file, `~` is home, `path:line:col` jumps, and http(s) URLs go to the system's opener; a directory opens the file picker on it, as opening a directory does. A server's document link (`textDocument/documentLink`, resolved with `documentLink/resolve` when needed) at the cursor wins, including `#L<line>` and `#<line>,<col>` fragments. Watched files: servers register `workspace/didChangeWatchedFiles` watchers at runtime (string and relative glob patterns, watch kinds, unregistration), and hang reports its own writes, creates, renames and deletes that match them. Open files are checked for changes made elsewhere once a second (modification time and size, without a watcher dependency): an unmodified buffer reloads as one undoable change of the differing span, a modified one keeps its text with a warning, a deleted file is reported, and servers that watch the file hear of it. `:reload`/`:rl` and `:reload-all`/`:rla` take the files' text on demand. File operations: `:move`/`:mv` asks servers with `workspace/willRenameFiles` (their edits, such as imports, are applied first), renames the file and sends `didRenameFiles`; writing a new file sends `didCreateFiles`; creates, renames and deletes from workspace edits send the `did…` notifications. Filters use the servers' glob patterns. Pull diagnostics (`textDocument/diagnostic`) are asked for each open document whenever a new version has been sent, one request per document at a time, with the previous result id; reports, unchanged answers and related documents are placed like published ones, and `workspace/diagnostic/refresh` asks again. Saving sends `willSave`, applies `willSaveWaitUntil` edits (one second at most, then the file is written without them), auto-formats, writes and sends `didSave`. **M6 begun:** `space h` (`select_references_to_symbol_under_cursor`) selects every use from `textDocument/documentHighlight`, the use under the cursor primary. Snippets select their first tabstop; in insert mode `tab` and `shift+tab` move between tabstops ($1, $2, … then $0 or the end), mirrored tabstops become several cursors, and the first key that types or deletes replaces a selected placeholder. The session ends at the last stop or on leaving insert mode. Completion items are resolved (`completionItem/resolve`, keeping the list's default `data`) when selected, and their detail and documentation show beside the menu; an item inserted before it was resolved gets its additional edits, such as imports, when the answer arrives. Inlay hints (`textDocument/inlayHint`, with `workspace/inlayHint/refresh`) are asked for the whole document after each edit, move with edits until the answer arrives, and are drawn dimmed before the character they belong to; `:inlay-hints [on|off]` toggles them, and gopls gets its hint settings turned on. Horizontal scrolling counts the hints before the cursor; the column in the status line does not.
>
> **Gaps found in `typefox.dev/lsp` v0.2.0**, worked around in `internal/lsp/normalize.go`: "boolean | options" capabilities are typed as options only (`"hoverProvider": true` does not decode), a bare `textDocumentSync` kind does not decode, and `workspaceFolders.changeNotifications` is typed as a string only. `jsonrpc2.Dial` ties the connection to the dial context, so a start timeout must not reach it. Worth reporting upstream.
- `$/setTrace`, `$/logTrace`, `window/logMessage` and `telemetry/event` go to a log per server, shown by `:lsp-log`.
- `client/registerCapability` and `client/unregisterCapability` are supported for every feature that allows dynamic registration. `:lsp-info` shows what each server offers.
- Work-done progress (`$/progress`, `window/workDoneProgress/create`, `window/workDoneProgress/cancel`) appears in the status line, and pressing cancel there cancels it. Partial results are shown as they arrive for references, symbols and workspace symbols.

### Feature coverage

| Area | Messages | What the user gets |
| --- | --- | --- |
| Document sync | `textDocument/didOpen`, `didChange` (incremental or full), `willSave`, `willSaveWaitUntil`, `didSave`, `didClose` | Edits from `Change`. `willSaveWaitUntil` edits are applied before writing, with a time limit. |
| Workspace | `workspace/didChangeWorkspaceFolders`, `workspace/workspaceFolders`, `workspace/configuration`, `workspace/didChangeConfiguration`, `workspace/didChangeWatchedFiles` | Settings come from the Zirric config. Watches use fsnotify with the server's glob patterns. |
| File operations | `workspace/willCreateFiles`, `didCreateFiles`, `willRenameFiles`, `didRenameFiles`, `willDeleteFiles`, `didDeleteFiles` | Creating, renaming and deleting files in hang lets the server fix imports. |
| Diagnostics | `textDocument/publishDiagnostics`, `textDocument/diagnostic`, `workspace/diagnostic`, `workspace/diagnostic/refresh` | Push and pull. Gutter signs, inline text, a picker, related information, tags for unused and deprecated code, links to code descriptions. |
| Completion | `textDocument/completion`, `completionItem/resolve` | Snippets with tabstops, placeholders, choices and variables. Insert or replace ranges, item defaults, commit characters, additional edits, resolve on demand, documentation popup. |
| Inline completion | `textDocument/inlineCompletion` | Ghost text, accepted whole or word by word. |
| Signatures | `textDocument/signatureHelp` | Popup with the active parameter, retriggered as you type. |
| Hover | `textDocument/hover` | Markdown through glamour, from all servers. |
| Navigation | `textDocument/definition`, `declaration`, `typeDefinition`, `implementation`, `references` | Jump, or a picker for several results. Location links are followed with their selection range. |
| Highlights | `textDocument/documentHighlight` | Other uses of the symbol under the cursor. |
| Symbols | `textDocument/documentSymbol`, `workspace/symbol`, `workspaceSymbol/resolve` | Pickers, an outline, breadcrumbs in the status line, and the function and type text objects and jumps (`m i f`, `] f`, `] t`). |
| Hierarchies | `textDocument/prepareCallHierarchy`, `callHierarchy/incomingCalls`, `outgoingCalls`, `textDocument/prepareTypeHierarchy`, `typeHierarchy/supertypes`, `subtypes` | A tree picker you can expand step by step. |
| Code actions | `textDocument/codeAction`, `codeAction/resolve`, `workspace/executeCommand` | Lightbulb marker, picker grouped by kind, disabled actions shown with their reason, source actions on save if configured. |
| Code lens | `textDocument/codeLens`, `codeLens/resolve`, `workspace/codeLens/refresh` | Virtual lines above the code, run by key or click. |
| Links | `textDocument/documentLink`, `documentLink/resolve` | Opened with a key or a click. |
| Colors | `textDocument/documentColor`, `textDocument/colorPresentation` | Color swatches; a picker for other notations. |
| Formatting | `textDocument/formatting`, `rangeFormatting`, `rangesFormatting`, `onTypeFormatting` | Format the file, the selection or every selection. Optionally on save. |
| Rename | `textDocument/prepareRename`, `textDocument/rename` | Inline prompt with the suggested name and range. |
| Linked editing | `textDocument/linkedEditingRange` | Editing one tag name edits the other. |
| Folding | `textDocument/foldingRange`, `workspace/foldingRange/refresh` | Folds. Without a server, folds follow indentation. **Built, first step (indentation):** closed folds live in the editor per buffer (not per window, unlike Vim; simpler, and enough so far) as the starts of their first and last hidden lines, moved through edits and dropped when their lines go. `z a` (`toggle_fold`) folds the block indented deeper than the cursor's line, or than the nearest shallower line above it, moving the cursor to that header as Vim does, and unfolds a folded header; `z R` (`open_all_folds`) unfolds all, `z M` (`close_all_folds`) folds every outermost block (the server's ranges if it named any, else the indented blocks) and moves cursors in them to their headers. Helix has no folding; the keys follow Vim's, in Helix's `z` view mode. `j`/`k` (and their visual-line forms) step over a fold; any other command that leaves a cursor in one opens it (`afterCommand`, and the app's `scroll` for selections set from outside). Hidden lines take no rows in drawing, scrolling, `ctrl+d`-style steps and clicks; the header shows `⋯ N lines`, and a click past the header's text (on the marker) unfolds it (`foldMarkerAt`). **Server ranges:** the shown buffer's server is asked for `textDocument/foldingRange` (with `lineFoldingOnly`, so a closing brace stays shown) after each edit, one request at a time, and again on `workspace/foldingRange/refresh`; the editor keeps the ranges as line starts moved through edits. `z a` takes the smallest range the cursor's line heads, else the smallest it is inside, and falls back to indentation where the server names none (some servers only fold comments or imports). |
| Selection | `textDocument/selectionRange` | `alt+o` and `alt+i`. Without a server, they grow and shrink through brackets and quotes. |
| Semantic tokens | `textDocument/semanticTokens/full`, `full/delta`, `range`, `workspace/semanticTokens/refresh` | The main source of colors (section 8). Theme rules per token type and modifier. Range for the visible lines first, then delta updates. |
| Inlay hints | `textDocument/inlayHint`, `inlayHint/resolve`, `workspace/inlayHint/refresh` | Virtual text with tooltips, clickable label parts and a toggle. |
| Inline values | `textDocument/inlineValue`, `workspace/inlineValue/refresh` | Implemented with the protocol. Shown once DAP exists. |
| Monikers | `textDocument/moniker` | `:lsp-moniker` and the plugin API. No dedicated UI. **Built:** `:lsp-moniker` shows each moniker as `scheme:identifier (kind, unique in level)` in the message line; plugins can send the request with `hang.Request`. |
| Virtual documents | `workspace/textDocumentContent`, `workspace/textDocumentContent/refresh` | Read-only buffers for URIs that aren't files, such as decompiled sources. |
| Edits from the server | `workspace/applyEdit` | All document change forms, including create, rename and delete files, and change annotations that ask for confirmation. Applied as one undo step. |
| Messages from the server | `window/showMessage`, `window/showMessageRequest`, `window/showDocument` | Notifications, a picker for the answer, opening a document or URL. |
| Notebooks | `notebookDocument/didOpen`, `didChange`, `didSave`, `didClose` | **Left out:** hang has no notebook editing. The capability is not advertised. |
| Extensions | any method name | Plugins send requests and notifications with `hang.Request` and register handlers for server-specific messages, such as rust-analyzer's. |

### How LSP is verified

- **A conformance suite** runs against a fake server built with `typefox.dev/lsp`'s `ServerHandler`. There is at least one test per message in the table, covering capability negotiation, dynamic registration, cancellation, partial results, version races and server crashes.
- **Recorded sessions** with real servers are replayed in CI: `gopls`, `rust-analyzer`, `typescript-language-server`, `pyright`, `clangd` and `zirric lsp`.
- `:lsp-info` lists each message the server supports next to what hang does with it.

## 8. Syntax

**LSP semantic tokens are the main source of colors. hang builds without cgo.**

Highlighting comes from providers behind one Go interface, `syntax.Provider`. Each returns colored ranges for a document version. Later providers win where they cover a range.

| Layer | Provider | When |
| --- | --- | --- |
| 1 | Chroma lexer, chosen by the language definition | Every file, from the first frame |
| 2 | LSP semantic tokens | Once a server that supports them answers |
| later | tree-sitter | Only in builds with the `treesitter` build tag |

- **Chroma** lexes on a goroutine, one run at a time. Until the result arrives, old colors move with the edit; a result for an older version is moved through the changes since. **Built:** each run lexes the whole text, about 70 ms for a 4,000-line Go file and 150 ms for 8,000 lines. Resuming from a saved state every 100th line, as first planned, needs Chroma's lexer state stack, which its API does not expose (only a named start state); it waits until large files make it necessary. **Since:** texts over 256 KiB (about a second to lex 20,000 lines, ten for 200,000) are lexed around the lines shown, 1,000 lines either side, from a line start as if the text began there, like Vim's `syntax sync minlines`: a comment or string opened further above can be colored wrongly. The result replaces that part of the colors, which elsewhere move with the edits until the window shows them and they are lexed again. Colors are moved through edits in one pass (`text.Mapper`).
- **Line layouts** are remembered (`keepLayout`) by editor, text version, line, wrap and tab width, and the hints, lenses and blame laid out with the line, so scrolling, moving by rows and drawing lay out a long line once per change; drawing styles only the rows a window shows. Scrolling counts at most a screen of rows. A 1 MB line (minified JSON) moves and scrolls in under a millisecond; an edit in it lays it out again, about 100 ms, as layouts are not incremental.
- **Many selections** are mapped through a change in one pass (`posMapper` walks the change set once for the sorted ranges, starting over only for a position before the last); mapping each position from the start made typing with 20,000 cursors take a second. It now takes about 120 ms.
- **Semantic tokens** are requested for the visible lines first, then for the whole file, then updated with deltas. Most servers need a while after starting before they send any, so Chroma colors are what you see first.
- **Themes** map both Chroma's token classes and LSP token types to the same named styles, so the colors do not jump when semantic tokens arrive.
- **Zirric itself:** Chroma has no Zirric lexer, and `zirric lsp` has no semantic tokens yet. hang therefore ships a Chroma lexer for Zirric, written as one XML file.
- **Indentation** without syntax trees: keep the previous line's indent, indent after the openers and dedent on the closers the language definition lists. Servers that offer `onTypeFormatting` or formatting do the rest.

> **Built (M4), the first half:** Helix's behaviour without a syntax tree, checked in 120 recorded cases. The indent unit is detected from the first 1,000 lines as Helix does (tabs, or 1 to 16 spaces), and is a tab when unsure. `>` and `<` indent and unindent the selected lines; enter drops whitespace before the cursor and indents to the old line's level in whole units; tab inserts a unit when only whitespace is left of every cursor and otherwise does nothing (Helix moves to the end of the syntax node there); backspace in the indentation removes back to the previous unit. Still to do: openers and closers per language, and a per-language default unit.

> **Built (M4): `.editorconfig`.** `internal/editorconfig` follows the specification: files up to `root = true`, nearer files and later sections win, `unset`, and the globs `*`, `**`, `?`, `[...]`, `[!...]`, `{a,b}` (nested) and `{1..3}`. `indent_style`, `indent_size` and `tab_width` set the indent unit over the detected one; `trim_trailing_whitespace` and `insert_final_newline` change the buffer on save, as one undoable change. `tab_width` sets how wide tabs are drawn and counted (cursor columns, vertical moves, indentation, formatting options; 4 by default). New lines take the file's line break (`\r\n` when its first line ends so), or `end_of_line` (`lf`, `crlf`), which also rewrites every line break on save as part of the save's undo step. `max_line_length` adds a ruler at its column, beside the `rulers` option's (Helix ignores `.editorconfig`; Vim's plugin can do the same with `colorcolumn`). `charset` (`utf-8`, `utf-8-bom`, `latin1`, `utf-16le`, `utf-16be`) chooses how the file is read and written; without it a byte order mark decides, as in Helix, which supports many more encodings (via encoding_rs) and keeps a buffer's encoding the same way. The buffer's text is always UTF-8: `decode` and `encode` (`encoding.go`) convert at the file's edge, a BOM is never part of the text, UTF-16 is written with its BOM, and a character latin1 cannot hold fails the save. Global search and replace-all read files that are not open by their BOM only (reading every file's `.editorconfig` would cost too much); replace-all reads its matching files again with their `charset` before changing them. Not yet: `end_of_line = cr`, and other encodings (Shift JIS, Windows-1252 and so on).

### tree-sitter later

`syntax.Provider` leaves room for tree-sitter without changing anything else. A build with the `treesitter` tag adds a provider that uses the cgo bindings, plus the syntax-tree movements from section 5. Releases for selected platforms, such as macOS and Linux on amd64 and arm64, can ship that build. All others ship the pure Go build. `:syntax-info` shows which providers a binary has.

## 9. Files, search and git

- Saving writes a temporary file and renames it over the original, keeping permissions and following symlinks. Files that disappear are reported, not recreated.
- fsnotify reloads files changed outside hang that have no unsaved edits. When there are edits, hang asks.
- Workspace search walks files on goroutines, honors `.gitignore`, and streams results into the picker.

> **Built (M4):** buffers, and pickers for files (`space f`) and buffers (`space b`). Pickers rank with fzf's algorithm (`github.com/junegunn/fzf/src/algo`, pure Go): space-separated terms match in any order, and a term with an upper-case letter is case-sensitive. The file list comes from `git ls-files --cached --others --exclude-standard`, or a walk that skips hidden folders outside a repository; it is capped at 100,000 files and not streamed yet. Buffers share registers, macros and the clipboard. Commands: `:open`, `:buffer-next`/`:bn`, `:buffer-previous`/`:bp`, `:buffer-close`/`:bc`, `:write-all`/`:wa`, `:write-quit-all`/`:wqa`, `:quit-all`/`:qa`; `g n` and `g p` switch buffers. `:q` refuses while any buffer has unsaved changes.
- Git change markers compare against the index. hang does not need a `git` binary for them.

> **Built (M4), differently:** markers compare against git's index (since `:stage-hunk`; Helix compares against `HEAD`): staged changes lose their marks, `:reset-diff-change` discards only unstaged ones, and staging, unstaging, `alt+s` and `:commit` reload every buffer's base (a load already running is repeated: `baseStale`). The base is read with `git show :./<file>`, so they need a `git` binary for now; without one, or outside a repository, there are no markers. The line diff is Myers' algorithm in `internal/diff` (under 1 ms for a small edit in 20,000 lines; past 4,000 edits it splits the texts at lines found once in each, in order, and compares the parts again: patience diff, so a reformatted file or a replace across it keeps separate hunks and `:stage-hunk` stages only those selected; a part without such lines becomes one hunk). It runs in the background like highlighting, and a save reloads the base. `] g`, `[ g`, `] G` and `[ G` jump between changes and match Helix in 29 recorded cases; the oracle takes a `base` text, which it commits to a fresh repository. Reading git without the binary (go-git, or the index format) is still to do.
- Unsaved edits are written to a recovery file every few seconds. A crashed or killed session can be restored.

> **Built (M4):** every 2 seconds, buffers changed since their last copy are written in the background to `$XDG_STATE_HOME/hang/recovery` (default `~/.local/state/hang/recovery`), one JSON file per file, named after a hash of its absolute path, readable by the user only and replaced atomically. Saving, `:q!`, `:buffer-close!` and undoing back to the saved text remove the copy. Opening a file with a copy left by a session that ended offers `:recover` (one undoable change) and `:recover-discard`; until then the copy is not overwritten. A copy whose process still runs is reported as another session editing the file. Buffers without a file name are not copied yet.

## 10. MCP and agents

With Go, both directions are possible:

- **Agent Client Protocol (ACP) first.** hang starts an agent, shows its edits as changes to review, lets it read unsaved buffers and approves its tool calls. It can also tell the agent which MCP servers to use.
- **hang as an MCP server** over a local socket, offering buffers, selections, diagnostics and LSP results to agents running elsewhere.

Both share `jsonrpc`, run on their own goroutines and change text only through `Change`.

## 11. Milestones

| # | Result |
| --- | --- |
| M1 | `text` and `keys`, with Helix and Vim key sequences passing as table tests |
| M2 | Bubble Tea app: open, edit and save one file, undo, submap popup, real cursor |
| M3 | Zirric config and plugins, the `hang-api` repository, `hang config init`, reload, a stuck plugin handled |
| M4 | Splits, buffers, pickers, search, registers, macros, git markers, recovery, Chroma highlighting, indentation |
| M5 | LSP part 1: lifecycle, sync, diagnostics, semantic tokens, completion with snippets, hover, signatures, navigation, symbols, LSP movements from section 5, formatting, rename, code actions, workspace edits |
| M6 | LSP part 2: every remaining row of section 7, the conformance suite complete |
| M7 | Freeze the plugin API and tag `hang-api` v1.0.0 |
| M8 | ACP, then the MCP server |
| later | tree-sitter builds, a Vim-like preset |

> **M4 built.** Splits: the layout is a tree of windows split side by side or stacked, shared equally, with a border column between windows side by side and a status line per window. A window's id names a view in its buffer's editor, so each window keeps its own selection; the other views' selections follow every change, undo and redo, as in Helix. Keys: `ctrl+w` `v` `s` `w` `q` `o` `h` `j` `k` `l` (and their `ctrl+` and arrow forms); commands `:vsplit`/`:vs [file]`, `:hsplit`/`:sp [file]`; `:q` closes the window while others remain. Closing a buffer moves every window showing it to the next one. `ctrl+w H/J/K/L` swap the focused window with its neighbour (the focus moves with it), `ctrl+w t` transposes the split holding it, and `ctrl+w n s`/`n v` split on a new scratch buffer, as in Helix. Rulers as Helix's `rulers`: columns counted from 1, drawn as the theme's `surface` background on the cells of that column (text, past the line's end and past the file's end), except where a selection or cursor already has a background; they move with the horizontal scroll. In the config the option is a list of Ints; lists of Strings serve the statusline options. Resizing windows (Helix has none): `ctrl+w >`/`<` change the width, `+`/`-` the height, by the count, as in Vim, and `=` evens them out. The space comes from the neighbour in the nearest split of that direction (the next one, or the previous for the last), which keeps at least a column or two rows. Every sibling then remembers the cells it had (`node.size`) and the layout shares the room by those weights, so proportions survive a terminal resize; unsized nodes get an even share. Selection commands ported from Helix and checked with the oracle: `J`/`alt+J` (join lines, dropping a continued comment's token), `alt+,` (remove primary), `&` (align), `_` (trim), `(`/`)` (rotate primary), `alt+(`/`alt+)` (rotate contents, in groups of a count), `alt+:` (face forward), `alt+-`/`alt+_` (merge all or consecutive), `X`/`alt+x` (extend or shrink to line bounds), `` ` ``/`` alt+` `` (lower or upper case), `alt+d`/`alt+c` (delete or change without yanking). Insert mode has Helix's keys: arrows, `home`, `end` (onto the line break), `delete`/`ctrl+d`, `ctrl+h`, `ctrl+w`/`alt+backspace` and `alt+d`/`alt+delete` (words), `ctrl+u`/`ctrl+k` (to line start or end), `ctrl+j`, `shift+tab` (an indent unit) and `ctrl+s` (an undo checkpoint). `K`/`alt+K` keep or remove the selections a regex matches, `g j`/`g k` move by lines, `[ space`/`] space` add empty lines above or below. `g |` (column count), `g .` (the last change), `g t`/`g c`/`g b` (window top, center, bottom, keeping the margin), `] p`/`[ p` (paragraphs) and `ctrl+a`/`ctrl+x` (increment or decrement the selected integer: decimal, `0x`, `0o`, `0b`, with `_` separators and zero padding; the `#` register adds one more per selection; dates and times too, see below). `alt+u`/`alt+U` move through the history in the order changes were made, across undo branches (Helix's earlier/later). `ctrl+c`/`space c` toggle comments, `space alt+c` line comments, `space C` block comments, as Helix's comment.rs; each language's tokens come from a table taken from Helix's languages.toml, keyed by the Chroma lexer (unknown languages use `#` and `/* */`). Shell commands as Helix's: `|` pipes each selection through a command, `alt+|` pipes ignoring the output, `!`/`alt+!` insert or append a command's output, `$` keeps the selections a command accepts. They run synchronously in `sh -c` (Options.Shell overrides it); stderr wins over stdout, as in Helix. `alt+.` repeats the last repeatable motion count times, as Helix's repeat_last_motion: f/t/F/T (keeping whether they extended), paragraphs, diagnostics, changes, symbol jumps and text objects mark themselves Repeatable. `ctrl+w f`/`ctrl+w F` open the files under the cursors in horizontal or vertical splits; `ctrl+z` suspends hang (tea.Suspend). More space pickers: `space F` (files in the buffer's folder), `space j` (the window's jumps, newest first), `space ?` (the command palette: every built-in command with its help and the keys bound to it in the current mode, user config included, then every `:` command from `commandDocs` with what it takes; choosing runs it, or opens the `:` prompt with the name of a command that takes arguments), `space '` (reopens the last picker as it was) and `space w` (the window menu). `space /` searches the workspace's files (those the file picker lists, skipping binary and large files) with a regex, case-insensitive unless it has an upper-case letter, again as the pattern changes; `space g` lists the files git reports changed (modified, added or untracked, deleted, renamed, conflicted). `g a` returns to the buffer the window showed before (toggling), `g m` to the other buffer edited last in the window, as Helix's docs_access_history and last_modified_docs. `g w` labels the visible words of two or more word characters (nearest the cursor first, alternating forward and back) with two letters drawn over them; typing a label selects that word, extending in select mode, as Helix's goto_word. The app tells the editor its viewport (SetViewport) before each key. `space e`/`space E` open the file explorer on the workspace root or the buffer's folder: a picker of one folder's entries, folders first, `../` on top; choosing a folder lists it, a file opens. `J`/`alt+J` drop a joined line's comment token when it continues the same comment (the language's line tokens, longest first), as Helix. `:tutor` and `hang --tutor` open hang's own tutor (`internal/app/tutor.txt`, written for hang rather than taken from Helix's, since hang's keys and course differ) as an unsaved buffer; a test does each exercise with the keys it gives, so the tutor cannot drift from the keymap. `:log-open` differs from Helix's, which opens its log file: hang has no log file, so it lists the status line's messages of the session (the last 1,000, with their time, errors marked), recorded at the end of each `Update` when the message changed. More typable commands from Helix: the aliases bclose, bnext, bprev, hs; `:buffer-close-others`/`:bco`, `:buffer-close-all`/`:bca` (and `!`); `:write!`, `:write-quit!`/`:x!`, `:write-all!`, `:write-quit-all!` (create missing folders, quit discarding); `:cquit [code]`; `:new`, `:vnew`, `:hnew`; `:earlier`/`:later [n]` (steps only); `:goto`/`:g <line>`; `:echo`, `:noop`, `:redraw`; `:pwd`, `:cd`; `:update`; `:character-info`; `:encoding` (utf-8 only). Part 2 of Helix's typable commands: `:sort [-r] [-i]` (multiple selections), `:pipe`/`:|`, `:pipe-to`, `:insert-output`, `:append-output`, `:sh`/`:!` (output in a popup), `:read`/`:r` (inserted at each head), `:clear-register [r]`, `:yank-join [sep]`, the `clipboard-*` and `primary-clipboard-*` yank/paste commands, `:show-clipboard-provider`, `:yank-diagnostic [r]`, `:line-ending [lf|crlf]` (converts the file), `:indent-style [tabs|n]`, `:set-language`/`:lang`. Part 3: `:reflow [width]` (a port of textwrap 0.16's refill with optimal fit, as Helix; checked against it), `:reset-diff-change`/`:diffget`, `:lsp-stop [names]`, `:config-open`, and `:set`/`:get`/`:toggle` for hang's options (see the option table below). `ctrl+a`/`ctrl+x` also step dates and times when the selection is exactly one, in Helix's 16 formats (days for dates, minutes for anything with a time, times wrap at midnight). Every color comes from a theme, a palette of about 25 roles (`internal/app/theme.go`); built in are `tokyonight` (the default), `tokyonight-day` and `ansi` (the terminal's own 16 colors). `:theme [name]` shows or switches it, `HANG_THEME` picks the one to start with; the config picks or changes one with `hang.theme` and `hang.color`. Soft wrap (`:set soft-wrap.enable true`, `:toggle soft-wrap.enable`; on by default, where Helix's is off) lays lines out as Helix's DocumentFormatter (`editor.LayoutLine`): words move to the next row whole unless longer than max-wrap (20 columns, at most a quarter of the width), continued rows keep the indent up to 40 columns (at most two fifths) and start with `↪ `. `j`/`k`/up/down are `move_visual_line_down/up` as in Helix and move by rows; `g j`/`g k` move by lines. Following the cursor, the page and half-page commands, `z j`/`z k`, `z t`/`z z`/`z b` and `g t`/`g c`/`g b` all count rows (a window's top is a line and a row of it). Inlay hints, color swatches and code lenses are virtual text in a wrapped line's layout (`editor.LayoutLineWith`), so they wrap with it as in Helix; the visual line motions do not see them yet. `=` on several selections sends one `textDocument/rangesFormatting` request when the server supports it (LSP 3.18), else one `rangeFormatting` per selection; `:config-reload` sends `workspace/didChangeConfiguration` with the new settings to running servers whose settings changed (and answers `workspace/configuration` with them). A workspace symbol that comes without a range (the client announces `resolveSupport` for `location.range`) is resolved with `workspaceSymbol/resolve` when chosen in `space S`, then jumped to. The cursor does not blink unless the `cursor-blink` option is on (Bubble Tea's cursors blink by default). `:color-presentation` asks the server (`textDocument/colorPresentation`) how the color under the cursor could be written instead and picks one, applying its edit or its label and its additional edits as one undo step. Locations in documents that are not files (a scheme a server lists in `workspace.textDocumentContent`, LSP 3.18) open with `workspace/textDocumentContent` as a buffer named by the URI; `:w` refuses it (`:w <path>` writes a copy), and `workspace/textDocumentContent/refresh` updates it unless it was edited. Semantic tokens: of documents from 1000 lines, the visible lines are asked for first with `textDocument/semanticTokens/range`, then the whole document; a server that only answers ranges is asked for the visible lines as they change, and earlier answers for other lines stay. From 72 columns, pickers show a preview of the selected item on their right, as Helix's: files with their Chroma colors (open buffers as edited, the first 256 KiB of others, binary files as such), the line of a search result, location, symbol or jump in the middle with the selection's background, and a folder's entries (the explorer, `space e`). Files are read once per picker. Long picker titles keep their end. The mouse, as Helix's (the `mouse` option, on by default; off gives the terminal its own selection back): a click puts the cursor on the grapheme drawn there (past a line's end on its last one, below the text at its end; soft-wrapped rows, tabs, hints and horizontal scrolling are taken into account) and focuses that window, dragging selects from where the button went down, alt-click adds a cursor, and the wheel scrolls the window under the pointer by 3 lines, keeping its cursor in view and the focus where it is; in a picker it moves the selection. `:replace <regex> <replacement>` (the shown buffer) and `:replace-all` (every workspace file global search would search, open buffers as edited) open a Replace picker: one item per match, `path:line  before → after`, all checked, with a preview; `tab` checks or unchecks the selected match and moves on, `ctrl+a` all that match the query, `enter` replaces the checked ones and `esc` none. Each buffer's replacements are one undo step, files not open are opened, a file changed since the search is left alone (and named), and nothing is written until `:wa`. The regex is the first word (`\s` or `\x20` for spaces) and follows global search's case rule; the replacement is the rest of the line with `$1`/`${name}` for groups. `alt+r` in the global search picker starts `:replace-all` with its pattern. Pickers can be checkable (`Picker.Checkable`). The user manual is a docmd site in `manual/` (`docmd.config.json`, pages in `manual/docs`; `npx @docmd/core dev` there). Its keys and commands pages are generated by `go run ./tools/docgen` from `editor.HelixModes()` and the command table in `internal/app/commanddoc.go`; tests fail when either page is stale or a typable command is undocumented, and every Zirric config in the manual is loaded by a test. The file picker lists folders too (after the files, with a trailing `/`): they preview their entries and open the explorer, where `backspace` on an empty query goes up. `hang config edit` opens `config.zirr` with the config folder as the working directory (creating the project first if it has no Cavefile). `:run` runs a shell command in its own process group and streams its output (escapes stripped, characters never split) into one reused output buffer shown in a split below; `:run` alone reruns, `:run-stop` and `Model.Close` stop it, and the buffer counts as saved after each chunk. Its stdin stays open: `:run-input [text]` sends a line or the selections (echoed into the output, written by a goroutine so a command that does not read cannot block hang), `:run-eof` closes it, and it closes when the command ends. The output buffer is read-only (`Editor.ReadOnly` refuses every change, undo and redo too; hang lifts it for its own appends), and insert mode in it types into the command as a terminal line: echoed after `› ` (every line of input is, also from `:run-input`; output arriving mid-line makes further typing marked again), `backspace` takes back, `enter` sends, `ctrl+d` sends the rest and closes, pastes send whole lines. Lens and code action commands in `lsp.ClientCommands` are carried out by hang, which says so in the client's `experimental.commands` capability: rust-analyzer's `rust-analyzer.runSingle` (its run lenses appear only for such clients) becomes a shell-quoted cargo (or shell) command run with `:run` in the runnable's folder with its environment. Inline completions (`textDocument/inlineCompletion`, LSP 3.18, as GitHub Copilot's server answers them) are completion menu items, not ghost text: whenever the menu is asked for, every server offering them is asked too, alongside the first server that completes, and each answer joins the open menu as it arrives (the picked item stays picked). An inline item's label is its first line (`…` when there are more), its detail the server's name; it replaces the server's range with the whole suggestion, and its command (Copilot's acceptance report) runs with `workspace/executeCommand` after it was inserted, as any completion item's command now does. Each item keeps the client, version and text of the answer it came from. Servers for every file: `Files["*"]` serves every other file, `"!.ext"`/`"!name"` leaves files out, and an empty language id is detected (`lsp.DetectLanguageID`: the id a server of the file's language would send, else a table of common ids, else `plaintext`). Such servers attach after the file's own servers, which keeps them first for single-server requests. The API has `hang.global(name, command, except)` and `hang.copilot()` (0.8.0); 0.9.0 adds the `hang.Execute(line)` effect, which runs a `:` command line (`applyPlugin` now returns the commands such lines start), and `hang.execute(mode, keys, line)`, a binding to one with the line as its help; a `copilot-language-server` program gets `editorInfo` and `editorPluginInfo` in its initialization options. `:copilot-sign-in` asks Copilot's server to `signIn`, copies the user code to the clipboard and asks (the `window/showMessageRequest` picker) whether to open GitHub; going on runs the returned `github.copilot.finishDeviceFlow` command, which opens the browser through `window/showDocument`, and waits up to 15 minutes. `:copilot-sign-out` sends `signOut`. The client handler takes servers' own notifications before the protocol's: Copilot's `didChangeStatus` is kept per server, and an Error (not signed in) or Warning shows in the status line, the former pointing to `:copilot-sign-in`. Copilot is a built-in server, like the others used only when its program is in `PATH` (the user's choice: installed means wanted; `hang.unserve(config, "copilot")` opts out). `:lsp-restart` restarts the buffer's servers and also looks again for servers of every open buffer that were installed since (servers for every file stay last). `:lsp-log` shows the shown buffer's servers' logs (or every server's, from a buffer none serves) in a reused read-only `[log] language servers` buffer: a header per server with its command, root and state, then its last 500 lines: `window/logMessage`, Copilot's statuses and sign-in errors. `:lsp-workspace-command [name [arguments]]`, as Helix's, picks from the commands the buffer's servers list in `executeCommandProvider` (labelled with the server) or runs one by name. The `:` prompt completes its first argument from the buffer's servers' commands. Arguments are JSON values separated by spaces (a bare word is a string; `%{buffer_uri}` expands to the buffer's URI, hang's own); `workspace/executeCommand` always carries `arguments`, `[]` for none. Workspace commands may run 10 minutes; the status line says when they finished and shows a non-trivial result (compact JSON, or the string), the popup shows it whole; an error about arguments explains how to give them. Pickers page with `ctrl+u`/`ctrl+d` and the page keys by the rows last drawn, as Helix's, but stop at the first and last item where Helix wraps (the user found the jump back to the top confusing; `up`/`down` still wrap), and `ctrl+u` no longer clears the query, and lay their labels out as columns (`picker.Columns`, padded by display width, as Helix's tables): symbols (name, kind, container, path), locations (place, line text), the command palette (name, help, keys) and workspace commands (name, server). The file tree (`space t`, hang's own) is a 30-column column left of the windows (shown from 61 columns): the workspace root's folders, folders first, `.git` left out, opened folders listed below them; it has its own focus, which takes keys before the windows (`j`/`k`, `l`/`enter` open, `h` closes or goes up, `esc` back to the windows, `space t`/`q` hide), and follows the shown buffer, opening the folders above its file. `space t` cycles: show and focus, from a window focus, from the tree hide. The explorer and the tree share `readDir`. A click on the tree selects the row and acts as `enter` (folders open or close, files open and take the focus), the wheel moves the selection, and a click in a window takes the focus from the tree. Each rebuild asks `git ls-files --others --ignored --exclude-standard --directory` and leaves out what git ignores (`I` toggles; nothing is hidden outside git). Each rebuild also reads `git status --porcelain` (paths relative to the repository's top, which may be reached through a symlink the tree's root does not use) and marks changed entries by color and a letter in the last two columns (`M`, `A`, `D`), and the folders above them with `•`; writes and index changes (`reloadBases`) rebuild the tree. `a`, `r` and `d` in the tree read a name (or `y`) in an input row drawn over the tree's last row (`treeInput`), then go through the same path as `:move`, `:delete` and workspace edits: `willFiles` (willCreate/willRename/willDelete, servers' edits applied first), then `createFile`/`renameFile`/`deleteFile`, which send the did- notifications and watched-file changes. `renameFile` now also moves the buffers of files inside a renamed folder; deleting a folder closes the buffers of its files. `:stage-hunk` stages the hunks under the selections against the index (not HEAD, which the gutter compares with): it reads `git show :path`, diffs it with the buffer's text, replaces only the hunks touching the selections' lines, and writes the result with `git hash-object -w` and `git update-index --cacheinfo` (keeping the file's mode; a file not in the index is added). No patch is built, so earlier partial staging and unsaved edits are fine. `:unstage-hunk` maps the selections' buffer lines to index lines through the index→buffer hunks (a changed line to its hunk's index lines) and puts HEAD's text back for the HEAD→index hunks touching them; a file not in HEAD that ends up empty leaves the index (`git rm --cached`). Both use `applyHunks`. The changed files picker (`space g`) previews each file's `git diff HEAD` (staged and unstaged, without git's file header, `+`/`-`/`@@` lines colored after cutting; untracked files show their text), and shows kind, staged state (staged, partly staged) and path as columns; `alt+s` (hang's own) runs `git add -A` on the selected file, or `git restore --staged` when all its changes are staged, then lists again and selects the same file (`Picker.Reselect`). `:commit [message]` commits what is staged; without a message it writes git's `COMMIT_EDITMSG` (`git rev-parse --git-path`) with an empty first line and the staged files as `#` comments, opens it, and marks the buffer (`commitIn`); writing it runs `git commit --cleanup=strip -F` that file after the write, then closes the buffer and shows git's summary line. An empty message is git's error and keeps the buffer. Nothing staged is refused up front. `:terminal [command]` (`:term`) runs the command (`sh -c`) or `$SHELL` on a pseudo-terminal (`creack/pty`, no cgo; `terminal_unix.go`, Windows refuses) emulated by Charm's `cvt` (the successor of the deprecated `x/vt`), in a read-only buffer (`buffer.term`) shown in a split below that takes the focus. Its window renders the emulator's screen (`cvt.Render`) instead of text, resizing emulator and pty to the window. While `typing`, every key press goes to the emulator as a `uv.KeyPressEvent` (tea's keys are ultraviolet's) before hang sees it, pastes too; `ctrl+\` (hang's own choice: shells rarely need it) hands keys back, `i`/`a`/`enter` resume. A reader goroutine feeds the program's output to the emulator and signals a redraw; another writes the emulator's input (keys, answers to queries) to the pty. Closing the buffer or `Model.Close` kills the program. Scrollback is cvt's (10000 lines): without the keys, `k`/`j`/arrows, `ctrl+u`/`ctrl+d`, `ctrl+b`/`ctrl+f`/page keys move `SetScrollOffset` (unless a key sequence is pending, so `ctrl+w k` still works), `g` goes live; a scrolled view is drawn with `Draw` into an ultraviolet `ScreenBuffer` (`Render` stays on the live screen); the wheel scrolls it unless on the alternate screen; a key sent to the program goes live again. `v` (without the keys) copies the terminal's text (`cvt.Text` from the oldest scrollback line to the screen's end; soft-wrapped rows joined; only the screen on the alternate screen) into a read-only `[terminal text]` buffer shown in the window, the cursor on the view's top line, so hang's own search, selection and yank serve instead of a terminal selection of its own. While typing, mouse events on the focused terminal's screen go to the program (`cvt.SendMouse`, which encodes them for the program's mouse mode and drops what it did not ask for): clicks, releases and motion always, the wheel only on the alternate screen (cvt turns it into arrow keys under alternate scroll), since on the main screen it scrolls hang's view of the history; cvt has no public way to ask whether a program wants the mouse. `dropScratch` leaves terminal buffers alone (they have no path and no text, and closing one kills its program). Inline blame (the `inline-blame` option, off by default; `:toggle inline-blame`): `git blame --porcelain --contents -` with the buffer's text, so unsaved lines show as "Not committed yet" and lines stay aligned; asked again when the buffer's version changed, one run at a time, and given up for files outside git. The focused window's cursor line gets `author, 3 days ago • summary` after it, dimmed like code lenses, also with soft wrap. `X` is `extend_line_above` (Helix has the command but no key; Helix's `X`, `extend_to_line_bounds`, keeps no key in hang, and the Helix oracle test binds it back). `ctrl+space` completes in insert mode and, in normal mode, enters insert mode first (`insert_completion`). Both are hang's own, at the user's request. `g ]` and `g [` go to the next and previous buffer, as `g n` and `g p` (hang's own; Helix binds neither). Copilot's servers get `textDocument/didFocus` whenever the shown buffer changes: its document's URI, or `{}` when the buffer is none of theirs. `rust-analyzer.showReferences` (its references and implementations lenses) and VS Code's `editor.action.showReferences` (other servers' reference lenses) are client commands too: their third argument, the locations, opens the locations picker (or jumps when there is one). `:runnables` asks `experimental/runnables` (servers announcing `experimental.runnables`) at the cursor and picks one, in the server's order, to run the same way. Prompts edit as Helix's: a cursor (left/right, ctrl+b/f, home/end, ctrl+a/e, alt+b/f), ctrl+w/alt+backspace, alt+d, ctrl+u/ctrl+k, delete, ctrl+r <register>, and a history per prompt on up/down (ctrl+p/n). The `:` prompt completes as you type, shown on a row above it; tab and shift+tab fill in the next or previous completion: command names and aliases, then files (`:open`, `:write`, `:read`, ...), options and boolean values (`:set`), themes and languages. `typableCommands` (`internal/app/cmdline.go`) lists every command with what it takes, and a test keeps it in step with the commands' switch statements. Scrolling as Helix: `ctrl+d`/`ctrl+u` move view and cursors half a page, `ctrl+f`/`ctrl+b` (and page keys, also in insert mode) move the view a page and the primary cursor only when the view leaves it; the view mode `z` (and sticky `Z`) aligns the view top, center or bottom on the cursor (`t`, `z`/`c`, `b`), centers its column (`m`), scrolls by lines (`j`/`k` with a count), pages, and searches. The margin around the cursor is the `scrolloff` option, 3 by default where Helix's is 5. Each window keeps where every buffer it showed was scrolled to, and shows it there again (Helix keeps a view's offset per document). The `indent-guides.render` option, as Helix's (off by default, `│` every indent width in the leading whitespace, hidden under cursors and selections); a blank line takes the smaller indent of the nearest non-blank lines above and below, so a block's guides go on through it; Helix's `character` and `skip-levels` are not offered, and the colour is the theme's `indentGuide` role, `selection` unless set. `:highlight-name` is Helix's `:tree-sitter-highlight-name` (kept as an alias) for hang's highlighting: the class under the cursor that a theme colours, the language server's when it gives one, otherwise the lexer's; Helix's other tree-sitter commands have nothing to show without tree-sitter. `:jumplist-clear` as Helix's. The status line is configurable as Helix's: `statusline.left`, `statusline.center` and `statusline.right` list elements by Helix's names (`mode`, `file-name`, `file-base-name`, `file-absolute-path`, `file-modification-indicator`, `diagnostics`, `selections`, `primary-selection-length`, `file-encoding`, `file-line-ending`, `file-type`, `position`, `position-percentage`, `total-line-numbers`, `spinner`, `version-control`, the branch loaded with the gutter's git base and so refreshed with it) and hang's own `buffer-index` and `pending-keys`; the defaults draw what hang always drew. Left elements are a space apart and right ones two, without Helix's `separator` and `spacer` elements or per-mode lists; a long file name loses its start to fit. The `bufferline` option, as Helix's (`never`, `always`, `multiple`): the open buffers by file name with `[+]` when changed, the shown one in the status line's colours; when they do not fit, the first ones give way until the shown one does; a click shows a buffer (Helix's bufferline takes no clicks). The `whitespace.render` option, as Helix's with its default characters, takes `none` (the default) or `all`; Helix's per-kind table (only tabs, only newlines) is not offered, and indent guides are drawn over the spaces they sit on; the colour is the theme's `whitespace` role, `selection` unless set. The `cursorline` option, as Helix's (off by default): every line with a cursor gets a background across the window, in the focused window only; its colour is the theme's `cursorLine` role, `statusBg` unless set. The `line-number` option, as Helix's: `relative` numbers lines by their distance from the primary cursor's line in the focused window outside insert mode, the cursor's line keeping its own number; hang leaves folded lines out of the distance (Helix has no folds), so it is the count `j` and `k` take. Auto-pairs (the `auto-pairs` option, on as in Helix: a port of Helix's auto_pairs.rs with its default pairs, including where each kind of range ends up, checked against Helix in 16 recorded cases that run with Helix's auto-pairs on; `backspace` deletes an empty pair; the language-specific pairs Helix takes from its languages.toml are not read). Text piped in (`git diff | hang`, as Helix: read before the program starts, shown first in a buffer without a file that counts as unchanged so `:q` quits; Bubble Tea reads keys from the terminal when stdin is not one; diffs, which Chroma's analysers miss, are recognized by their first line).

The Vim-style test preset runs from M1 on, so the key engine does not drift into supporting only Helix.

## 12. Testing

| Part | How |
| --- | --- |
| `text` | Unit tests and fuzzing: an edit followed by its inverse restores the text, and every position conversion round-trips. |
| `keys` | Tables of start text, keys and expected text with selections, for the Helix keymap and the Vim-style test preset. Cases are checked against Helix's own behavior. |
| `app` | Messages fed to `Update`; rendered frames compared with golden files. |
| `lsp` | The fake server and recorded sessions from section 7. |
| Zirric API | `zirric test` in hang's own `zirric/` folder, plus an example config tested in CI. |

## 13. Decisions

| Question | Decision |
| --- | --- |
| Highlighting | LSP semantic tokens first, Chroma as fallback, no cgo. tree-sitter later as an optional cgo build for selected platforms. |
| Plugin rights | Full rights, as in Neovim. |
| Distributing the Zirric API | Its own Git repository, `hang-api`, versioned with hang. |
| Vim | Helix movements for 1.0. The engine supports Vim's order; a Vim-like preset comes later, without ex commands. |
