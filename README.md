# hang

hang is a modal editor for the terminal. It moves and selects as
[Helix](https://helix-editor.com) does: you select first, then act on the
selection. It speaks the Language Server Protocol out of the box, and its
configuration and plugins are one [Zirric](https://zirric.knabel.dev)
project.

![hang opens a folder, edits every match at once, completes with gopls, runs the tests and shows the command palette](manual/docs/assets/demo.gif)

- **Helix's keys.** Normal, insert and select mode, multiple cursors,
  `space` and `g` menus, text objects, registers and macros.
- **Language servers.** Completion, hover, go to definition, references,
  rename, code actions, diagnostics, formatting and more, for Go, Zirric,
  Rust, TypeScript, Python and C, used as soon as they are installed.
- **Pickers with previews**, workspace search and replace, and output
  panes for the commands you run.
- **A configuration you can test.** Bindings, servers, options and themes
  are Zirric values, so `zirric test` checks your config like any other
  code.

## Build

hang needs Go 1.26 or newer and is built from source, next to the Zirric
sources it compiles your config with:

```bash
git clone https://code.knabel.dev/zirric-lang/zirric
git clone https://code.knabel.dev/zirric-lang/hang
cd hang
go build -o ~/.local/bin/hang ./cmd/hang
```

Then `hang .` opens the file picker on a folder, and `hang config edit`
opens your config.

## Documentation

The user manual is in [`manual/`](manual/docs/index.md), a
[docmd](https://docmd.io) site: `cd manual && npx @docmd/core dev`. The
design notes are in [`docs/design.md`](docs/design.md).

The demo above is recorded with [VHS](https://github.com/charmbracelet/vhs)
from [`docs/demo.tape`](docs/demo.tape): `vhs docs/demo.tape`.
