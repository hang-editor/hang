# Working on hang

Guidance for coding agents (and people) changing this repository. Keep it
current: when a rule, command or layout below changes, update this file in
the same commit.

hang is a modal terminal editor in Go. It started from Helix's way of
moving and selecting and evolves on its own; it speaks the Language
Server Protocol and is configured with a Zirric project.
`DESIGN.md` explains the design and records its decisions; read
the parts you touch.

## Layout

| Path | What |
|---|---|
| `cmd/hang` | The program: flags, `hang config edit`, starting the app. |
| `internal/editor` | The pure editor: text, selections, modes, keymaps, Helix's commands (`helix.go`). No I/O; effects are emitted and the app carries them out. |
| `internal/app` | The Bubble Tea model: windows, rendering, pickers, language servers, git, `:` commands. |
| `internal/lsp` | The language server client; `lsptest` is a fake server for tests. |
| `internal/dap` | The debug adapter client; `daptest` is a fake adapter for tests. |
| `internal/agent` | Running coding agents over the Agent Client Protocol (ACP); `agenttest` is a fake agent for tests. |
| `internal/mcp` | A Model Context Protocol server (newline-delimited JSON-RPC), for agents to use hang's tools. |
| `internal/proc` | Starting the language servers and debug adapters: os/exec, or in the browser the page's workers. |
| `cmd/hang-wasm`, `web/` | hang in the browser: `web/build.sh` builds `hang.wasm` (`cmd/hang-wasm`, run in a web worker by `web/hang-worker.js`, its screen drawn by xterm.js in `web/index.html`) and Zirric's `zirric.wasm`, which runs `zirric lsp`, `zirric dap` and `zirric run` in workers of their own; the project's files and the config live in memory (Zirric's `memfs.js`), kept by the page. Git, terminals, shell commands and agents are not available there. `web/test` tests the built page under Node. DESIGN.md's section 14 explains it. |
| `internal/config` | Loading the Zirric config project, and the starter config. |
| `internal/text`, `diff`, `syntax`, `keys`, `cmdargs`, `ui/picker`, ... | Building blocks. |
| `Cavefile`, `hang.zirr`, `commands/`, `_t/`, `api.go` | The `hang` Zirric API package at the repository's root, so Zirric's tools fetch it from hang's repository (`hang.zirr`, the module `hang`, written by hand, its version in `const version`; `commands/commands.zirr`, the module `hang.commands`, every built-in command as a type, written by `tools/docgen`; `api.go` embeds both). |
| `docs/` | The docs, a docmd site (`docs/pages/*.md`). |
| `assets/` | The logo, the mark, icons and terminal versions (`assets/README.md`); the docs have copies of those they use. Filenames in English. |
| `_tasks/docs` | The Zirric task `zirric task docs` (declared in the `Cavefile`, adapted from `github.com/zirric-lang/scripts`): writes the API reference, a page per module in `docs/pages/api`, from the modules' doc comments; a module's own documentation is the comment above its `mod` line. |
| `tools/docgen` | Writes the docs' keys and commands pages, the built-in server table on its language servers page, and `commands/commands.zirr`. |
| `tools/helix-oracle` | Records what real Helix does, for the oracle test. |
| `.github/workflows/` | CI on every push and pull request (`ci.yml`), the docs on GitHub Pages (`pages.yml`), releases for version tags (`release.yml`). |
| `.goreleaser.yaml` | How a release is built: macOS, Linux, Windows and FreeBSD archives and checksums; Debian, Alpine and Arch packages, published to the Forgejo package registry (`hang-editor` on code.knabel.dev); the cask in `hang-editor/homebrew-tap`. `release.yml` needs the secrets `HOMEBREW_TAP_TOKEN`, `FORGEJO_USER` and `FORGEJO_TOKEN`; without them those steps are skipped. |
| `demo/` | The VHS recording of the docs' and README's GIF (`demo.tape`) and the project it edits. |
| `ZIRRIC_BUGS.md`, `ZIRRIC_FEATURES.md` | Verified Zirric bugs; Zirric features hang could use: language server features `zirric lsp` lacks, and language features built-in commands need to move into Zirric. |

## Build and check

hang depends on Zirric (`github.com/zirric-lang/zirric` in
`go.mod`): a release, or a pushed commit of a branch when the user asks
for one; bump it with
`go get github.com/zirric-lang/zirric@vX.Y.Z` (or `@<commit>`). To try unpushed Zirric changes, add `replace … => ../zirric` locally
and don't commit it.

```bash
go build ./...
go vet ./...
go test -race -timeout 400s ./...          # the whole suite, before every commit
go run ./tools/docgen                      # after changing keys, commands or built-in servers (also writes commands/commands.zirr)
zirric test                                # after changing hang.zirr (the suite runs these too, with go.mod's Zirric)
zirric task docs                           # after changing hang.zirr or commands/commands.zirr: the API reference pages (CI checks they are current)
(cd docs && npx --yes @docmd/core@0.11.2 validate; rm -rf site)   # after changing the docs
PATH="$(go env GOROOT)/lib/wasm:$PATH" GOOS=js GOARCH=wasm go test ./internal/proc   # after changing internal/proc
./web/build.sh web/dist && (cd web/test && npm ci && npm test)    # after changing cmd/hang-wasm, web/ or what the browser runs
```

`TestZirricTests` (`zirric_test.go`) runs the API's Zirric tests (`_t`)
with the Zirric in `go.mod`, which a `zirric` on the machine may not be;
when they disagree, go.mod's is the one configs run with.

Run the whole suite before committing, not just the package you changed:
golden frames and generated pages fail elsewhere, and a test at the root
(`format_test.go`) fails for any Go file `gofmt` would change.

## Tests

- Drive the app as a user would: `m, _ := Open(files, Options{...})`,
  `sized(m, w, h)`, `d := drive(t, m)`, `d.press("space f")`,
  `keysOfText("text")` for typing, `d.until("what", cond)` for anything
  asynchronous, `frame(m)` for the screen.
- Tests must not touch the machine they run on:
  - the clipboard is replaced in `TestMain` (`memClipboard`);
  - `Options.RecoveryDir` empty disables recovery files, and
    `Options.StateDir` empty the remembered cursor positions;
  - `Options.Servers` lists language servers explicitly; tests use the fake
    (`lsptest.Config(".fake", "ENV=val")`), never real servers;
  - `Options.DiskPoll` zero disables polling for changed files;
  - git tests create their own repository in `t.TempDir()`; tests that
    let hang commit also set `GIT_CONFIG_GLOBAL` to `os.DevNull` and an
    identity (`commitRepo`), so the machine's git config (signing, hooks)
    stays out.
- `:terminal` tests run short real programs (`cat`, `sleep`) on a
  pseudo-terminal; they `defer m.Close()` or close the buffer so nothing
  outlives the test. The test key helper (`keyMsg`) sends `ctrl+`/`alt+`
  keys as a terminal does, as modifiers with a code.
- Golden frames (`internal/app/testdata`): update with
  `go test ./internal/app -run TestFrames/<name> -update` and look at the
  diff.
- `FuzzKeys` (`internal/editor/fuzz_test.go`) presses random keys and
  checks the selections stay valid, and that an editor given layout and
  column sources, as the app gives them, stays with one without (the
  text's length picks a soft wrap width); after changing commands, run
  `go test ./internal/editor -run '^$' -fuzz FuzzKeys -fuzztime 2m`. A
  failing input it writes to `testdata/fuzz/FuzzKeys` is committed with
  the fix, so plain `go test` keeps checking it. `FuzzChanges`
  (`internal/text`) does the same for ropes and change sets, against
  edits on a plain string.
- The Helix oracle test (`internal/editor/helix_test.go`) compares with
  `testdata/helix_expected.json`, recorded from real Helix by
  `tools/helix-oracle/oracle.py`. Where hang deliberately binds a key
  differently, the test binds Helix's command back; don't change the
  expectations to match hang.

## Docs that must stay in step

- A new key or typable command: its help in `internal/editor` or
  `internal/app/commanddoc.go`, then `go run ./tools/docgen`. Tests fail
  when `docs/pages/keys.md`, `commands.md` or `commands/commands.zirr` is stale
  or a command is undocumented. A new command is a new type in the API:
  bump its minor version.
- A new `:` command also needs its argument kind in `typableCommands`
  (`internal/app/cmdline.go`).
- A new built-in language server (`lsp.Defaults()`): `go run ./tools/docgen`
  rewrites the table between the marker lines in
  `docs/pages/language-servers.md`; a test fails when it is stale.
- User-visible behaviour: the docs page it belongs to, and a line under
  "Unreleased" in `docs/pages/changelog.md` (a change a config needs
  under "Changes your config needs").
- A changed default key the tutor teaches: `internal/app/tutor.txt`;
  `TestTutorExercises` does its exercises with the keys it gives.
- Design decisions: `DESIGN.md`.
  Finished TODO entries leave its TODO list.
- Zirric configs in the docs are loaded by a test, so they must work.

## Conventions

- Helix's behaviour was the starting point, not a constraint: hang
  evolves independently, and user-facing text describes hang on its own
  terms rather than by comparison (the README and the docs' home page
  credit Kakoune and Helix once). Note a difference from Helix in
  `DESIGN.md` when it is a design decision worth explaining, not
  as a matter of course.
- Pure Go, no cgo.
- The Zirric API (`hang.zirr`): additions bump the minor version;
  ask before a breaking change.
- Comments and messages in plain English; messages say what happened and
  what to do next.
- A bug found in Zirric goes into `ZIRRIC_BUGS.md` with a minimal
  reproduction, expected and actual; a language server feature hang could
  use for Zirric files, or a language feature a built-in command needs
  to be written in Zirric, into `ZIRRIC_FEATURES.md`.

## Releases

A tag `vX.Y.Z` is hang's version and the hang API's at once: configs pin
the API with `@cave.Version("vX.Y.Z")`, and `hang --version` prints
`hang.zirr`'s `const version`. To release, bump that version (the minor
for API additions, else the patch), rename the changelog's
"Unreleased" to the version with its date, and say the version on the
docs' home page (`TestDocsNameTheVersion` checks both), commit, and tag
the commit with the same version; `release.yml` refuses a tag that differs, then GoReleaser
publishes the release. Tag and push only when the user says to.
`goreleaser release --snapshot --clean` builds a release locally into
`dist/` (ignored).

## Commits

- Commit on `main`; push only when asked.
- One feature or fix per commit, with its tests and docs, and a message
  that says what changed for the user.
