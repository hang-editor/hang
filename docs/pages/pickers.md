---
title: "Pickers and search"
description: "Find files, buffers, symbols and text; search and replace across the workspace."
---

# Pickers and search

A picker is a list you narrow down by typing. Words match fuzzily and
in any order; an upper-case letter makes the match case-sensitive.

| Keys | Picker |
|---|---|
| `space f`, `space F` | files of the workspace, of the buffer's folder |
| `space e`, `space E` | file explorer at the workspace root, at the buffer's folder |
| `space b` | open buffers |
| `space j` | jumps |
| `space s`, `space S` | symbols of the document, of the workspace |
| `space d`, `space D` | diagnostics of the document, of the workspace |
| `space g` | files changed since the last commit |
| `space o` | files used before, the latest first: where hang remembers the cursor for |
| `space /` | global search |
| `space ?` | every command, those keys run and the `:` commands |
| `space '` | the last picker again |

In a picker, `up` and `down` (or `ctrl+p`, `ctrl+n`, `tab`) move,
`ctrl+u` and `ctrl+d` (or `page up` and `page down`) move by a page and
stop at the first and last item, where `up` and `down` wrap around,
`home` and `end` to the first and last item, `enter` opens and `esc`
closes. The mouse wheel moves too.

What you type filters the items. `left` and `right` (or `ctrl+b` and
`ctrl+f`) move in the search, `alt+left` and `alt+right` by a word,
`ctrl+e` to its end; `backspace` and `delete` delete before and after
the cursor, `ctrl+w` the word before it.

## Symbols as a tree

`space s` shows the file's symbols as a tree when the language server
nests them: types and functions first, `right` opens one to show what
it holds (methods, fields, local definitions), and `left` closes it or
goes to the one around it. The picker opens at the symbol the cursor is
in. Typing searches every symbol, opened or not, as a list.

## Files and folders

The file picker lists the workspace's folders after its files, with a
`/` at the end: type `sub/` to find one. Its preview shows what it holds,
and `enter` opens the file explorer there. In the explorer, `enter` on a
folder goes into it and `backspace`, with nothing typed, goes up.

## The file tree

`space t` shows the workspace as a tree on the left of the windows and
moves the focus into it. `j` and `k` move, `l` opens a folder, `h`
closes it or goes to the folder above, and `enter` opens a file and
returns to it. `esc` goes back to the windows and keeps the tree; there,
`space t` focuses the tree again, and in the tree `space t` (or `q`)
hides it. The tree marks the file shown and opens the folders above it.

With the mouse, a click on a folder opens or closes it, a click on a
file opens it, and the wheel moves through the tree. The tree leaves out
what git ignores; `I` in the tree shows it too, or hides it again.

In a git repository, changed files show in color with a letter at the
right edge: `M` modified, `A` added or new, and folders holding changes
get a `•`. The marks follow your writes, staging and commits.

The tree changes files too. The name to give shows in its last row:
`enter` confirms, `esc` cancels.

- `a` adds a file in the selected folder (or next to the selected
  file) and opens it; a name ending in `/` makes a folder, and
  `pkg/util.go` makes both.
- `r` renames the selected file or folder. Open buffers follow, and
  language servers that support it update what refers to it, such as
  imports.
- `d` deletes it, folders with what they hold, after you press `y`; the
  buffers of deleted files close.

## Previews

When the terminal is at least 72 columns wide, the selected item is
previewed on the right: a file's text with its colors, a search result
or symbol with its line marked in the middle, a folder's entries. Open
buffers show their unsaved changes.

## Search in a buffer

`/` and `?` search forward and backward with a regular expression; `n`
and `N` go to the next and previous match; `*` searches for the
selection.

## Global search

`space /` searches every file of the workspace (the folder hang was
started in, without what `.gitignore` leaves out). The pattern is a Go
regular expression, case-insensitive unless it has an upper-case
letter.

## Replace

```text
:replace <regex> <replacement>       in the selections, or the buffer
:replace-all <regex> <replacement>   in every file global search searches
```

`:replace` replaces in the selections when one of them covers more
than a character (after `x`, or `v` and a motion), and in the whole
buffer when they are only cursors (`;` collapses them).

The regex is the first word: quote it to write a space in it
(`"one two"`), or write `\s` or `\x20`. Everything after it is the
replacement, spaces included; `$1` and `${name}` insert what a group
matched (`$1_old` is group 1 and `_old`), and `$$` a dollar sign. Without them, `:replace` asks for the regex, then the
replacement.

Both open the **Replace** picker, one line per match:
`path:line  before → after`. Every match starts checked.

| Keys | What they do |
|---|---|
| `tab` | check or uncheck the selected match, then go to the next |
| `ctrl+a` | check or uncheck every match the typed text shows |
| `enter` | replace the checked matches |
| `esc` | replace nothing |

In the global search picker, `alt+r` starts `:replace-all` with the
search's pattern; type the replacement and press `enter`.

::: callout tip "Nothing is written yet"
Replacements change buffers, not files: files that were not open are
opened. Each file's replacements undo with one `u`. `:wa` writes them
all. A file that changed after the search is left alone, and hang names
it.
:::
