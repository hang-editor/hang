<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo/hang-logo-dark.svg">
    <img src="assets/logo/hang-logo-light.svg" alt="hang" height="56">
  </picture>
</h1>

hang is a modal editor for the terminal. It moves and selects as
[Helix](https://helix-editor.com) does: you select first, then act on the
selection. It speaks the Language Server Protocol out of the box, and its
configuration and plugins are one [Zirric](https://zirric.knabel.dev)
project.

![hang opens a folder, edits every match at once, completes with gopls, runs the tests and shows the command palette](manual/docs/assets/demo.gif)

- **Helix's keys.** Normal, insert and select mode, multiple cursors,
  `space` and `g` menus, text objects, registers and macros, folding,
  auto-pairs, the mouse. `hang --tutor` teaches them in a few minutes.
- **Language servers.** Completion, hover, go to definition, references,
  rename, code actions, diagnostics, formatting, inlay hints, semantic
  highlighting, call trees and more. Over 50 servers, from Go, Rust and
  TypeScript to Lithia and Zig, are used as soon as they are installed.
- **Pickers with previews** for files, symbols (as a tree), diagnostics
  and search results, a file tree beside the text, and search and replace
  across the workspace, choosing which matches to replace.
- **Git and programs at hand.** Changes in the gutter, staging hunks,
  committing, inline blame; output panes for the commands you run, and
  terminals in a window.
- **A debugger under `space G`.** Breakpoints, conditional, logging and
  counting ones too, stepping, threads, the stack, variables as a tree,
  watches, evaluating the selection and debugging the test under the
  cursor, over the Debug Adapter Protocol: Delve for Go, debugpy for
  Python, lldb-dap and js-debug for Node are used when installed, and
  the config adds others.
- **Agents can read along.** `hang mcp` lets an AI agent read the files
  you have open, unsaved changes included, your selections and the
  language servers' diagnostics, over the Model Context Protocol.
- **Picks up where you left off.** Files open where the cursor was, with
  their breakpoints, `hang --restore` brings back the files and splits you had, and unsaved
  changes survive a crash.
- **A configuration you can test, and plugins that do things.** Bindings,
  servers, options and themes are Zirric values, so `zirric test` checks
  your config like any other code; the status line, a bufferline,
  relative numbers, indent guides and visible whitespace are options.
  Plugins react to files being opened and saved, run programs and web requests in the background, show
  pickers and panes, and bring modes of their own.

## Install

Download hang for macOS, Linux, Windows or FreeBSD from the
[releases](https://github.com/hang-editor/hang/releases) and put `hang`
on your `PATH`. Or build it with Go 1.26 or newer:

```bash
GOPRIVATE=code.knabel.dev/zirric-lang go install github.com/hang-editor/hang/cmd/hang@latest
```

`GOPRIVATE` lets Go fetch Zirric, which hang compiles your config with,
straight from its host, since Google's module proxy cannot. From a
checkout, `go build -o ~/.local/bin/hang ./cmd/hang` does the same.
`hang --version` says which version you have.

Then `hang .` opens the file picker on a folder, and `hang config edit`
opens your config.

## Documentation

The user manual is at
[hang-editor.github.io/hang](https://hang-editor.github.io/hang/), built
from [`manual/`](manual/docs/index.md), a [docmd](https://docmd.io) site: `cd manual && npx @docmd/core dev`. The
design notes are in [`docs/design.md`](docs/design.md).

The demo above is recorded with [VHS](https://github.com/charmbracelet/vhs)
from [`docs/demo.tape`](docs/demo.tape): `vhs docs/demo.tape`.

## License

hang is licensed under the [Mozilla Public License 2.0](LICENSE).
