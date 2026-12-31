---
title: "Getting started"
description: "Build hang, open files and folders, and find your way around."
---

# Getting started

## Install hang

Every [release](https://github.com/hang-editor/hang/releases) has hang
for macOS, Linux, Windows and FreeBSD: download it and put `hang` on
your `PATH`. The package managers below install it and keep it up to
date (from 0.23.0 on). `hang --version` says which version you have.

### Homebrew, on macOS and Linux

```bash
brew tap hang-editor/tap
brew install hang
```

### Debian and Ubuntu

```bash
sudo curl https://code.knabel.dev/api/packages/hang-editor/debian/repository.key \
  -o /etc/apt/keyrings/hang-editor.asc
echo "deb [signed-by=/etc/apt/keyrings/hang-editor.asc] https://code.knabel.dev/api/packages/hang-editor/debian trixie main" \
  | sudo tee /etc/apt/sources.list.d/hang-editor.list
sudo apt update
sudo apt install hang
```

### Alpine

```bash
echo 'https://code.knabel.dev/api/packages/hang-editor/alpine/v3.23/main' \
  | sudo tee -a /etc/apk/repositories
sudo curl -JO https://code.knabel.dev/api/packages/hang-editor/alpine/key
sudo mv key /etc/apk/keys/hang-editor.rsa.pub
sudo apk add hang
```

### Arch

Add the repository's signing key:

```bash
curl -o hang-editor.gpg https://code.knabel.dev/api/packages/hang-editor/arch/repository.key
sudo pacman-key --add hang-editor.gpg
sudo pacman-key --lsign-key 'hang-editor@noreply.code.knabel.dev'
```

Then the repository, at the end of `/etc/pacman.conf`:

```toml
[hang-editor.code.knabel.dev]
SigLevel = Required
Server = https://code.knabel.dev/api/packages/hang-editor/arch/extras/$arch
```

And install it with `sudo pacman -Sy hang`.

### With Go

Go 1.27 or newer builds hang from source:

```bash
go install github.com/hang-editor/hang/cmd/hang@latest
```

From a checkout, `go build -o ~/.local/bin/hang ./cmd/hang` does the
same.

::: callout tip
The language servers hang knows are started only when they are
installed. See [Language servers](/language-servers) for the list.
:::

## Open files

```bash
hang main.go README.md   # edit files, each in its own buffer
hang main.go:42:5        # open a file at line 42, column 5
git diff | hang          # read what is piped in, into a buffer without a file
hang .                   # work in a folder: the file picker opens on it
hang                     # an empty scratch buffer, with the start screen
hang --restore           # the files open when hang last quit here
hang --tutor             # a short course in hang's keys
hang --help              # the usage, with the config folder
hang --version           # hang's version, which is its config API's too
```

A missing file opens empty and is created when you write it.

Started without a file, hang shows its mark and five first steps: `space f`
to open a file, `space o` to open one used before, `space ?` to find a command, `:tutor` to learn the keys
and `:q` to quit. The start screen goes as soon as you type or open a
file.

## The first minutes

hang starts in **normal mode**. Keys move, select and act; they do not
type.

| Keys | What they do |
|---|---|
| `i`, `a` | insert before or after the selection |
| `esc` | back to normal mode |
| `h` `j` `k` `l` or arrows | move |
| `w`, `b`, `e` | select the next word, the previous one, to the word's end |
| `x` | select the line |
| `d`, `c`, `y`, `p` | delete, change, yank (copy), paste |
| `u`, `U` | undo, redo |
| `space f` | open a file |
| `space ?` | every command, searchable |
| `:w`, `:q`, `:wq` | write, quit, both |

Press `space` or `g` and wait: a menu shows what follows.

`hang --tutor`, or `:tutor` at any time, opens a short course with
exercises to do in place; it is never saved.

## Nothing gets lost

hang keeps a copy of unsaved changes in
`~/.local/state/hang/recovery` (or `$XDG_STATE_HOME/hang/recovery`).
After a crash, open the file again and use `:recover` or
`:recover-discard`. Files changed on disk by another program are
reloaded when the buffer has no unsaved changes.

`:w` writes a new file in place of the old one, so a crash never
leaves half a file. A file with other names (a hard link), or in a
folder hang may not add files to, is written over instead, so that it
stays one file. It refuses to replace what it would lose: a file
another program changed since hang read it (`:reload` takes that
version), another file that exists (`:w other.txt`), and a read-only
file. It also stops at a folder that doesn't exist. `:w!` writes
anyway, keeping a read-only file read-only, and creates the missing
folders. Neither writes to a named pipe or a device.

hang also remembers where the cursor was in each file, and its
breakpoints, for the last 1,000 files, in `positions.json` next to the
recovery folder: opening a file again puts the cursor back there and
sets the breakpoints again. When hang quits, it notes the
files open in the working directory (in `sessions.json`, beside it);
`hang --restore`, or `:session-restore` while working, opens them again,
each where it was, in the windows and splits you had. A file deleted
since, or one hang may no longer read, is left out and named in the
message.
