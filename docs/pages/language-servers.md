---
title: "Language servers"
description: "Which servers hang starts, what they give you, and the keys to use them."
---

# Language servers

hang starts a language server for a file when one serves its type and
is installed (its program is in your `PATH`), once for each workspace
root. The root is the nearest folder with one of the server's root
markers (a marker may be a pattern, as `*.csproj`). Installed a server while hang runs? `:lsp-restart` restarts the
buffer's servers and starts any that were installed since.
`hang config health` lists which are installed and which are missing,
and `hang config health go` those for one language
(see [Check what is installed](/configuration#check-what-is-installed)).

<!-- built-in servers: written by go run ./tools/docgen -->

| Name | Runs | Files | Root markers | Formats on write |
|---|---|---|---|---|
| `gopls` | `gopls` | `.go`, `go.mod`, `go.work` | `go.work`, `go.mod`, `.git` | yes |
| `zirric` | `zirric lsp` | `.zirr`, `Cavefile` | `Cavefile`, `.git` | yes |
| `lithia` | `lithia lsp stdio` | `.lithia` | `Potfile`, `.git` |  |
| `rust-analyzer` | `rust-analyzer` | `.rs` | `Cargo.toml`, `.git` | yes |
| `typescript-language-server` | `typescript-language-server --stdio` | `.cjs`, `.js`, `.jsx`, `.mjs`, `.ts`, `.tsx` | `package.json`, `tsconfig.json`, `.git` |  |
| `pyright` | `pyright-langserver --stdio` | `.py` | `pyproject.toml`, `setup.py`, `.git` |  |
| `clangd` | `clangd` | `.c`, `.cc`, `.cpp`, `.h`, `.hpp` | `compile_commands.json`, `.clangd`, `.git` |  |
| `bash-language-server` | `bash-language-server start` | `.bash`, `.bash_profile`, `.bashrc`, `.profile`, `.sh`, `.zsh`, `.zshrc` | `.git` |  |
| `clojure-lsp` | `clojure-lsp` | `.clj`, `.cljc`, `.cljs`, `.edn` | `deps.edn`, `project.clj`, `bb.edn`, `.git` |  |
| `csharp-ls` | `csharp-ls` | `.cs`, `.csx` | `*.sln`, `*.csproj`, `.git` |  |
| `dart` | `dart language-server --client-id=hang` | `.dart` | `pubspec.yaml`, `.git` | yes |
| `docker-langserver` | `docker-langserver --stdio` | `.dockerfile`, `Containerfile`, `Dockerfile` | `.git` |  |
| `elixir-ls` | `elixir-ls` | `.ex`, `.exs` | `mix.exs`, `.git` |  |
| `elm-language-server` | `elm-language-server` | `.elm` | `elm.json`, `.git` |  |
| `erlang_ls` | `erlang_ls` | `.erl`, `.hrl` | `rebar.config`, `.git` |  |
| `gleam` | `gleam lsp` | `.gleam` | `gleam.toml`, `.git` | yes |
| `haskell-language-server` | `haskell-language-server-wrapper --lsp` | `.cabal`, `.hs`, `.lhs` | `hie.yaml`, `cabal.project`, `stack.yaml`, `Setup.hs`, `.git` |  |
| `jdtls` | `jdtls` | `.java` | `pom.xml`, `build.gradle`, `build.gradle.kts`, `.git` |  |
| `vscode-json-language-server` | `vscode-json-language-server --stdio` | `.json`, `.jsonc` | `.git` |  |
| `kotlin-language-server` | `kotlin-language-server` | `.kt`, `.kts` | `settings.gradle`, `settings.gradle.kts`, `.git` |  |
| `texlab` | `texlab` | `.bib`, `.cls`, `.sty`, `.tex` | `.latexmkrc`, `latexmkrc`, `.git` |  |
| `lua-language-server` | `lua-language-server` | `.lua`, `.rockspec` | `.luarc.json`, `.luacheckrc`, `.stylua.toml`, `selene.toml`, `.git` |  |
| `marksman` | `marksman server` | `.markdown`, `.md` | `.marksman.toml`, `.git` |  |
| `ocamllsp` | `ocamllsp` | `.ml`, `.mli` | `dune-project`, `dune-workspace`, `.git` |  |
| `zls` | `zls` | `.zig`, `.zon` | `build.zig`, `.git` | yes |
| `yaml-language-server` | `yaml-language-server --stdio` | `.yaml`, `.yml` | `.git` |  |
| `terraform-ls` | `terraform-ls serve` | `.hcl`, `.tf`, `.tfvars` | `.terraform`, `.git` |  |
| `ruby-lsp` | `ruby-lsp` | `.gemspec`, `.rake`, `.rb`, `Gemfile`, `Rakefile` | `Gemfile`, `.git` |  |
| `metals` | `metals` | `.sbt`, `.sc`, `.scala` | `build.sbt`, `build.sc`, `build.mill`, `.scala-build`, `.git` |  |
| `sourcekit-lsp` | `sourcekit-lsp` | `.swift` | `Package.swift`, `.git` |  |
| `vscode-css-language-server` | `vscode-css-language-server --stdio` | `.css`, `.less`, `.scss` | `package.json`, `.git` |  |
| `vscode-html-language-server` | `vscode-html-language-server --stdio` | `.htm`, `.html`, `.xhtml` | `package.json`, `.git` |  |
| `taplo` | `taplo lsp stdio` | `.toml` | `.git` |  |
| `nil` | `nil` | `.nix` | `flake.nix`, `.git` |  |
| `purescript-language-server` | `purescript-language-server --stdio` | `.purs` | `spago.yaml`, `spago.dhall`, `bower.json`, `.git` |  |
| `fsautocomplete` | `fsautocomplete` | `.fs`, `.fsi`, `.fsx` | `*.fsproj`, `*.sln`, `.git` |  |
| `serve-d` | `serve-d` | `.d`, `.di` | `dub.json`, `dub.sdl`, `.git` |  |
| `crystalline` | `crystalline --stdio` | `.cr` | `shard.yml`, `.git` |  |
| `perlnavigator` | `perlnavigator --stdio` | `.pl`, `.pm`, `.t` | `cpanfile`, `Makefile.PL`, `.git` |  |
| `intelephense` | `intelephense --stdio` | `.php`, `.phtml` | `composer.json`, `.git` |  |
| `vala-language-server` | `vala-language-server` | `.vala`, `.vapi` | `meson.build`, `.git` |  |
| `v-analyzer` | `v-analyzer` | `.v`, `.vsh`, `v.mod` | `v.mod`, `.git` |  |
| `millet` | `millet-ls` | `.fun`, `.sig`, `.sml` | `millet.toml`, `.git` |  |
| `fennel-ls` | `fennel-ls` | `.fnl` | `flsproject.fnl`, `.git` |  |
| `jsonnet-language-server` | `jsonnet-language-server -t --lint` | `.jsonnet`, `.libsonnet` | `jsonnetfile.json`, `.git` |  |
| `ada_language_server` | `ada_language_server` | `.adb`, `.ads` | `alire.toml`, `*.gpr`, `.git` |  |
| `glsl_analyzer` | `glsl_analyzer` | `.comp`, `.frag`, `.geom`, `.glsl`, `.tesc`, `.tese`, `.vert` | `.git` |  |
| `ols` | `ols` | `.odin` | `ols.json`, `.git` |  |
| `svls` | `svls` | `.sv`, `.svh` | `.svls.toml`, `.git` |  |
| `vim-language-server` | `vim-language-server --stdio` | `.vim`, `.vimrc`, `vimrc` | `.git` |  |
| `graphql-lsp` | `graphql-lsp server -m stream` | `.gql`, `.graphql` | `.graphqlrc`, `.graphqlrc.yml`, `graphql.config.js`, `package.json`, `.git` |  |
| `nextflow-lsp` | `nextflow-lsp` | `.nf`, `nextflow.config` | `nextflow.config`, `.git` |  |
| `copilot` | `copilot-language-server --stdio` | every file but `.env`, `.envrc` | `.git` |  |

<!-- end of built-in servers -->

Servers marked in the last column format the file before it is
written. To add, change or remove servers, see
[The config project](/configuration#language-servers).

## What you get

| Keys | What they do |
|---|---|
| `g d`, `g D`, `g y`, `g i` | go to definition, declaration, type definition, implementation |
| `g r` | references |
| `g c`, `g C` | callers, and the functions called (the call hierarchy) |
| `g t`, `g T` | supertypes, subtypes (the type hierarchy) |
| `space k` | hover documentation |
| `space r` | rename the symbol |
| `space a` | code lenses on the line, then code actions |
| `space h` | select the symbol's references in this file |
| `space s`, `space S` | document and workspace symbols |
| `space d`, `space D` | diagnostics |
| `] d`, `[ d` | next, previous diagnostic |
| `=` | format the selections |
| `alt+o`, `alt+i` | expand, shrink the selection by syntax |

While you type, completion opens by itself; `ctrl+space` (or `ctrl+x`
in insert mode) opens it by hand, and in normal mode starts inserting
first. `tab` and `shift+tab` move in it, `enter` accepts, `esc` closes it and
leaves insert mode, `ctrl+c` only closes it. Signature help appears inside a call's
parentheses.

Also shown without asking: diagnostics, inlay hints (`:inlay-hints` or
the `lsp.display-inlay-hints` option turn them off), semantic
highlighting over the built-in colors, color swatches before color
literals, and code lenses, dimmed after the lines they belong to.

`space a` offers the code lenses on the cursor's line before the code
actions there; `:code-lens` runs the line's lens at once. rust-analyzer's
"▶ Run" and "▶ Run Test" lenses run with [`:run`](/editing): their cargo
command, in the crate's folder, with its output in the pane below,
where `:run` alone runs it again and `:run-stop` stops it. Lenses such
as rust-analyzer's "3 references" or "2 implementations" list those
places in a picker. Its "Debug" lenses build the test or program with
cargo, without running it, and debug what was built with lldb-dap (see
[Debugging](/debugging)), its arguments, folder and environment those
rust-analyzer gives. [`zirric lsp`](https://zirric.knabel.dev/tooling/language-server)'s "⚙ Debug test" and "⚙ Debug tests"
lenses debug one test or a whole test module with `zirric dap`.

A lens's or code action's command says in the status line when it
finished and how long it took, with its result: what the server said
meanwhile, else the last thing its work reported, such as
`run test finished in 3.2s: all tests passed`. When it failed, as tests
that fail, the status line says so as an error, and what the server
said, as the tests' output, opens in a popup. Commands that
go on after the server answered, as gopls's tests do, finish when that
work ends; until then the status line shows its progress. A result the
server tells just after, as `zirric lsp`'s test summary, is added to the
line.

Other things a server tells you, notices, warnings and errors, show in
the message line as `server: what it said`; what it only logs goes to
`:lsp-log`.

When a server misbehaves, `:lsp-log` shows what the buffer's servers
logged, their errors and whether they run, in a read-only buffer; run
it again to bring it up to date.

`:lsp-workspace-command` (`space A`) lists the commands the buffer's servers offer
for the whole workspace, such as organizing imports or reloading the
project, and runs the one you pick; `:lsp-workspace-command <name>` runs
one directly, and `tab` completes the names. The status line says when it finished, with what the
server answered (the whole answer in a popup when it is long).

Some commands take arguments, such as gopls's `gopls.run_tests`. Give
them after the name as JSON values, separated by spaces; a plain word is
a string, and `%{buffer_uri}` is the file's URI:

```
:lsp-workspace-command gopls.run_tests {"URI": "%{buffer_uri}", "Tests": ["TestHello"]}
```

Without arguments such a command fails, and the error says so.

`:rust-runnables` lists everything rust-analyzer can run at the cursor, the
nearest first, such as the test under it, its module's tests and the
crate's binaries; choosing one runs it the same way.

## Commands

| Command | What it does |
|---|---|
| `:lsp-info` | the servers of the buffer and what they can do |
| `:lsp-restart`, `:lsp-stop` | restart, stop the buffer's servers |
| `:format` | format the whole buffer |
| `:incoming-calls`, `:outgoing-calls` | the call hierarchy (`g c`, `g C`) |
| `:supertypes`, `:subtypes` | the type hierarchy (`g t`, `g T`) |
| `:lsp-moniker` | the symbol's monikers, its names across projects |
| `:color-presentation` | other ways to write the color under the cursor |

The call and type hierarchies open as trees: `right` on an entry asks
the server the same question about it, so you can follow callers of
callers, or supertypes of supertypes, step by step; `left` closes it.
