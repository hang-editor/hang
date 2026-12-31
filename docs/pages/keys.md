---
title: "Keys"
description: "Every key hang binds by default, mode by mode and menu by menu."
---

<!-- Generated from hang's keymaps by go run ./tools/docgen. Do not edit. -->

# Keys

These are hang's default keys, generated from its keymaps. A key that
opens a menu (a submap) leads to its own table below; press it and wait
to see the menu in hang too. Counts go before a key (`3w`), or after a menu's
key (`g 10 g` goes to line 10, as `10 g g` does), and
`"` and a register name before a key that yanks, pastes or records.
[Key bindings](/bindings) shows how to change them.

## Normal mode

| Key | Command | What it does |
|---|---|---|
| `h` | `:move-char-left` | Move left |
| `left` | `:move-char-left` | Move left |
| `l` | `:move-char-right` | Move right |
| `right` | `:move-char-right` | Move right |
| `j` | `:move-visual-line-down` | Move down |
| `down` | `:move-visual-line-down` | Move down |
| `k` | `:move-visual-line-up` | Move up |
| `up` | `:move-visual-line-up` | Move up |
| `w` | `:move-next-word-start` | Move to start of next word |
| `b` | `:move-prev-word-start` | Move to start of previous word |
| `e` | `:move-next-word-end` | Move to end of next word |
| `W` | `:move-next-long-word-start` | Move to start of next WORD |
| `B` | `:move-prev-long-word-start` | Move to start of previous WORD |
| `E` | `:move-next-long-word-end` | Move to end of next WORD |
| `t` | `:find-till-char` | Move till next occurrence of char |
| `f` | `:find-next-char` | Move to next occurrence of char |
| `T` | `:till-prev-char` | Move till previous occurrence of char |
| `F` | `:find-prev-char` | Move to previous occurrence of char |
| `home` | `:goto-line-start` | Goto line start |
| `end` | `:goto-line-end` | Goto line end |
| `g` | menu | see `g` below |
| `m` | menu | see `m` below |
| `alt+o` | `:expand-selection` | Expand selection to parent syntax node |
| `alt+up` | `:expand-selection` | Expand selection to parent syntax node |
| `alt+i` | `:shrink-selection` | Shrink selection to previously expanded syntax node |
| `alt+down` | `:shrink-selection` | Shrink selection to previously expanded syntax node |
| `alt+n` | `:select-next-sibling` | Select next sibling in the syntax tree |
| `alt+right` | `:select-next-sibling` | Select next sibling in the syntax tree |
| `alt+p` | `:select-prev-sibling` | Select previous sibling in the syntax tree |
| `alt+left` | `:select-prev-sibling` | Select previous sibling in the syntax tree |
| `]` | menu | see `]` below |
| `[` | menu | see `[` below |
| `ctrl+w` | menu | see `ctrl+w` below |
| `ctrl+b` | `:page-up` | Move page up |
| `pgup` | `:page-up` | Move page up |
| `ctrl+f` | `:page-down` | Move page down |
| `pgdown` | `:page-down` | Move page down |
| `ctrl+u` | `:page-cursor-half-up` | Move page and cursor half up |
| `ctrl+d` | `:page-cursor-half-down` | Move page and cursor half down |
| `z` | menu | see `z` below |
| `Z` | menu | see `Z` below |
| `>` | `:indent` | Indent selection |
| `<` | `:unindent` | Unindent selection |
| `=` | `:format-selections` | Format selection |
| `i` | `:insert-mode` | Insert before selection |
| `a` | `:append-mode` | Append after selection |
| `I` | `:insert-at-line-start` | Insert at start of line |
| `A` | `:insert-at-line-end` | Insert at end of line |
| `o` | `:open-below` | Open new line below selection |
| `O` | `:open-above` | Open new line above selection |
| `v` | `:select-mode` | Enter selection extend mode |
| `d` | `:delete-selection` | Delete selection |
| `c` | `:change-selection` | Change selection |
| `y` | `:yank` | Yank selection |
| `p` | `:paste-after` | Paste after selection |
| `P` | `:paste-before` | Paste before selection |
| `u` | `:undo` | Undo change |
| `U` | `:redo` | Redo change |
| `alt+u` | `:earlier` | Move backward in history |
| `ctrl+c` | `:toggle-comments` | Comment/uncomment selections |
| `alt+.` | `:repeat-last-motion` | Repeat last motion |
| `ctrl+z` | `:suspend` | Suspend and return to shell |
| `\|` | `:shell-pipe` | Pipe selections through shell command |
| `alt+\|` | `:shell-pipe-to` | Pipe selections into shell command ignoring output |
| `!` | `:shell-insert-output` | Insert shell command output before selections |
| `alt+!` | `:shell-append-output` | Append shell command output after selections |
| `$` | `:shell-keep-pipe` | Filter selections with shell predicate |
| `alt+U` | `:later` | Move forward in history |
| `x` | `:extend-line-below` | Select current line, if already selected, extend to next line |
| `;` | `:collapse-selection` | Collapse selection into single cursor |
| `alt+;` | `:flip-selections` | Flip selection cursor and anchor |
| `,` | `:keep-primary-selection` | Keep primary selection |
| `%` | `:select-all` | Select whole document |
| `~` | `:switch-case` | Switch (toggle) case |
| `K` | `:keep-selections` | Keep selections matching regex |
| `ctrl+a` | `:increment` | Increment item under cursor |
| `ctrl+x` | `:decrement` | Decrement item under cursor |
| `alt+K` | `:remove-selections` | Remove selections matching regex |
| `J` | `:join-selections` | Join lines inside selection |
| `alt+J` | `:join-selections-space` | Join lines inside selection and select spaces |
| `alt+,` | `:remove-primary-selection` | Remove primary selection |
| `&` | `:align-selections` | Align selections in column |
| `_` | `:trim-selections` | Trim whitespace from selections |
| `(` | `:rotate-selections-backward` | Rotate selections backward |
| `)` | `:rotate-selections-forward` | Rotate selections forward |
| `alt+(` | `:rotate-selection-contents-backward` | Rotate selections contents backward |
| `alt+)` | `:rotate-selection-contents-forward` | Rotate selection contents forward |
| `alt+:` | `:ensure-selections-forward` | Ensure all selections face forward |
| `alt+-` | `:merge-selections` | Merge selections |
| `alt+_` | `:merge-consecutive-selections` | Merge consecutive selections |
| `X` | `:extend-line-above` | Select current line, if already selected, extend to previous line |
| `alt+x` | `:shrink-to-line-bounds` | Shrink selection to line bounds |
| `` ` `` | `:switch-to-lowercase` | Switch to lowercase |
| `` alt+` `` | `:switch-to-uppercase` | Switch to uppercase |
| `alt+d` | `:delete-selection-noyank` | Delete selection without yanking |
| `alt+c` | `:change-selection-noyank` | Change selection without yanking |
| `r` | `:replace-char` | Replace with new char |
| `esc` | `:normal-mode` | Enter normal mode |
| `:` | `:command-mode` | Enter command mode |
| `/` | `:search` | Search for regex pattern |
| `?` | `:rsearch` | Reverse search for regex pattern |
| `n` | `:search-next` | Select next search match |
| `G` | `:goto-line` | Goto line |
| `C` | `:copy-selection-on-next-line` | Copy selection on next line |
| `alt+C` | `:copy-selection-on-prev-line` | Copy selection on previous line |
| `ctrl+o` | `:jump-backward` | Jump backward on jumplist |
| `ctrl+i` | `:jump-forward` | Jump forward on jumplist |
| `tab` | `:jump-forward` | Jump forward on jumplist |
| `ctrl+s` | `:save-selection` | Save current selection to jumplist |
| `N` | `:search-prev` | Select previous search match |
| `*` | `:search-selection-detect-word-boundaries` | Use current selection as the search pattern, automatically wrapping with `\b` on word boundaries |
| `alt+*` | `:search-selection` | Use current selection as search pattern |
| `s` | `:select-regex` | Select all regex matches inside selections |
| `S` | `:split-selection` | Split selections on regex matches |
| `alt+s` | `:split-selection-on-newline` | Split selection on newlines |
| `Q` | `:record-macro` | Record macro |
| `q` | `:replay-macro` | Replay macro |
| `.` | `:repeat-last-insert` | Repeat last insert |
| `R` | `:replace-with-yanked` | Replace with yanked text |
| `space` | menu | see `space` below |
| `ctrl+space` | `:insert-completion` | Insert before selection and invoke completion popup |

### Normal `g`

| Key | Command | What it does |
|---|---|---|
| `g g` | `:goto-file-start` | Goto line number <n> else file start |
| `g e` | `:goto-last-line` | Goto last line |
| `g h` | `:goto-line-start` | Goto line start |
| `g l` | `:goto-line-end` | Goto line end |
| `g s` | `:goto-first-nonwhitespace` | Goto first non-blank in line |
| `g d` | `:goto-definition` | Goto definition |
| `g f` | `:goto-file` | Goto files/URLs in selections |
| `g D` | `:goto-declaration` | Goto declaration |
| `g y` | `:goto-type-definition` | Goto type definition |
| `g i` | `:goto-implementation` | Goto implementation |
| `g r` | `:goto-reference` | Goto references |
| `g n` | `:buffer-next` | Goto next buffer |
| `g p` | `:buffer-previous` | Goto previous buffer |
| `g ]` | `:buffer-next` | Goto next buffer |
| `g [` | `:buffer-previous` | Goto previous buffer |
| `g \|` | `:goto-column` | Goto column |
| `g c` | `:incoming-calls` | Pick a caller of the function under the cursor |
| `g C` | `:outgoing-calls` | Pick a function the one under the cursor calls |
| `g t` | `:supertypes` | Pick a supertype of the type under the cursor |
| `g T` | `:subtypes` | Pick a subtype of the type under the cursor |
| `g .` | `:goto-last-modification` | Goto last modification |
| `g a` | `:goto-last-accessed-file` | Goto last accessed file |
| `g w` | `:goto-word` | Jump to a two-character label |
| `g m` | `:goto-last-modified-file` | Goto last modified file |
| `g k` | `:move-line-up` | Move up |
| `g j` | `:move-line-down` | Move down |

### Normal `m`

| Key | Command | What it does |
|---|---|---|
| `m m` | `:match-brackets` | Goto matching bracket |
| `m i` | `:select-textobject-inner` | Select inside object |
| `m a` | `:select-textobject-around` | Select around object |
| `m s` | `:surround-add` | Surround add |
| `m r` | `:surround-replace` | Surround replace |
| `m d` | `:surround-delete` | Surround delete |

### Normal `]`

| Key | Command | What it does |
|---|---|---|
| `] g` | `:goto-next-change` | Goto next change |
| `] f` | `:goto-next-function` | Goto next function |
| `] t` | `:goto-next-class` | Goto next type definition |
| `] T` | `:goto-next-test` | Goto next test |
| `] G` | `:goto-last-change` | Goto last change |
| `] d` | `:goto-next-diag` | Goto next diagnostic |
| `] D` | `:goto-last-diag` | Goto last diagnostic |
| `] p` | `:goto-next-paragraph` | Goto next paragraph |
| `] space` | `:add-newline-below` | Add newline below |

### Normal `[`

| Key | Command | What it does |
|---|---|---|
| `[ d` | `:goto-prev-diag` | Goto previous diagnostic |
| `[ D` | `:goto-first-diag` | Goto first diagnostic |
| `[ g` | `:goto-prev-change` | Goto previous change |
| `[ f` | `:goto-prev-function` | Goto previous function |
| `[ t` | `:goto-prev-class` | Goto previous type definition |
| `[ T` | `:goto-prev-test` | Goto previous test |
| `[ G` | `:goto-first-change` | Goto first change |
| `[ space` | `:add-newline-above` | Add newline above |
| `[ p` | `:goto-prev-paragraph` | Goto previous paragraph |

### Normal `ctrl+w`

| Key | Command | What it does |
|---|---|---|
| `ctrl+w w` | `:rotate-view` | Goto next window |
| `ctrl+w ctrl+w` | `:rotate-view` | Goto next window |
| `ctrl+w s` | `:hsplit` | Horizontal bottom split |
| `ctrl+w ctrl+s` | `:hsplit` | Horizontal bottom split |
| `ctrl+w v` | `:vsplit` | Vertical right split |
| `ctrl+w ctrl+v` | `:vsplit` | Vertical right split |
| `ctrl+w q` | `:wclose` | Close window |
| `ctrl+w ctrl+q` | `:wclose` | Close window |
| `ctrl+w o` | `:wonly` | Close windows except current |
| `ctrl+w ctrl+o` | `:wonly` | Close windows except current |
| `ctrl+w h` | `:jump-view-left` | Jump to left split |
| `ctrl+w ctrl+h` | `:jump-view-left` | Jump to left split |
| `ctrl+w left` | `:jump-view-left` | Jump to left split |
| `ctrl+w j` | `:jump-view-down` | Jump to split below |
| `ctrl+w ctrl+j` | `:jump-view-down` | Jump to split below |
| `ctrl+w down` | `:jump-view-down` | Jump to split below |
| `ctrl+w k` | `:jump-view-up` | Jump to split above |
| `ctrl+w ctrl+k` | `:jump-view-up` | Jump to split above |
| `ctrl+w up` | `:jump-view-up` | Jump to split above |
| `ctrl+w l` | `:jump-view-right` | Jump to right split |
| `ctrl+w ctrl+l` | `:jump-view-right` | Jump to right split |
| `ctrl+w right` | `:jump-view-right` | Jump to right split |
| `ctrl+w H` | `:swap-view-left` | Swap with left split |
| `ctrl+w J` | `:swap-view-down` | Swap with split below |
| `ctrl+w K` | `:swap-view-up` | Swap with split above |
| `ctrl+w L` | `:swap-view-right` | Swap with right split |
| `ctrl+w t` | `:transpose-view` | Transpose splits |
| `ctrl+w ctrl+t` | `:transpose-view` | Transpose splits |
| `ctrl+w >` | `:grow-view-width` | Widen the window by a column |
| `ctrl+w <` | `:shrink-view-width` | Narrow the window by a column |
| `ctrl+w +` | `:grow-view-height` | Heighten the window by a row |
| `ctrl+w -` | `:shrink-view-height` | Lower the window by a row |
| `ctrl+w =` | `:equalize-views` | Make all windows the same size |
| `ctrl+w f` | `:goto-file-hsplit` | Goto files in selections (hsplit) |
| `ctrl+w F` | `:goto-file-vsplit` | Goto files in selections (vsplit) |
| `ctrl+w n` | menu | see `ctrl+w n` below |

### Normal `z`

| Key | Command | What it does |
|---|---|---|
| `z z` | `:align-view-center` | Align view center |
| `z c` | `:align-view-center` | Align view center |
| `z a` | `:toggle-fold` | Fold or unfold the block at the cursor |
| `z R` | `:open-all-folds` | Unfold every fold |
| `z M` | `:close-all-folds` | Fold every outermost block |
| `z t` | `:align-view-top` | Align view top |
| `z b` | `:align-view-bottom` | Align view bottom |
| `z m` | `:align-view-middle` | Align view middle |
| `z T` | `:goto-window-top` | Goto window top |
| `z C` | `:goto-window-center` | Goto window center |
| `z B` | `:goto-window-bottom` | Goto window bottom |
| `z k` | `:scroll-up` | Scroll view up |
| `z up` | `:scroll-up` | Scroll view up |
| `z j` | `:scroll-down` | Scroll view down |
| `z down` | `:scroll-down` | Scroll view down |
| `z ctrl+b` | `:page-up` | Move page up |
| `z pgup` | `:page-up` | Move page up |
| `z ctrl+f` | `:page-down` | Move page down |
| `z pgdown` | `:page-down` | Move page down |
| `z ctrl+u` | `:page-cursor-half-up` | Move page and cursor half up |
| `z backspace` | `:page-cursor-half-up` | Move page and cursor half up |
| `z ctrl+d` | `:page-cursor-half-down` | Move page and cursor half down |
| `z space` | `:page-cursor-half-down` | Move page and cursor half down |
| `z /` | `:search` | Search for regex pattern |
| `z ?` | `:rsearch` | Reverse search for regex pattern |
| `z n` | `:search-next` | Select next search match |
| `z N` | `:search-prev` | Select previous search match |

### Normal `Z`

This menu stays open after a key, until `esc` or a key it does not have.

| Key | Command | What it does |
|---|---|---|
| `Z z` | `:align-view-center` | Align view center |
| `Z c` | `:align-view-center` | Align view center |
| `Z a` | `:toggle-fold` | Fold or unfold the block at the cursor |
| `Z R` | `:open-all-folds` | Unfold every fold |
| `Z M` | `:close-all-folds` | Fold every outermost block |
| `Z t` | `:align-view-top` | Align view top |
| `Z b` | `:align-view-bottom` | Align view bottom |
| `Z m` | `:align-view-middle` | Align view middle |
| `Z T` | `:goto-window-top` | Goto window top |
| `Z C` | `:goto-window-center` | Goto window center |
| `Z B` | `:goto-window-bottom` | Goto window bottom |
| `Z k` | `:scroll-up` | Scroll view up |
| `Z up` | `:scroll-up` | Scroll view up |
| `Z j` | `:scroll-down` | Scroll view down |
| `Z down` | `:scroll-down` | Scroll view down |
| `Z ctrl+b` | `:page-up` | Move page up |
| `Z pgup` | `:page-up` | Move page up |
| `Z ctrl+f` | `:page-down` | Move page down |
| `Z pgdown` | `:page-down` | Move page down |
| `Z ctrl+u` | `:page-cursor-half-up` | Move page and cursor half up |
| `Z backspace` | `:page-cursor-half-up` | Move page and cursor half up |
| `Z ctrl+d` | `:page-cursor-half-down` | Move page and cursor half down |
| `Z space` | `:page-cursor-half-down` | Move page and cursor half down |
| `Z /` | `:search` | Search for regex pattern |
| `Z ?` | `:rsearch` | Reverse search for regex pattern |
| `Z n` | `:search-next` | Select next search match |
| `Z N` | `:search-prev` | Select previous search match |

### Normal `space`

| Key | Command | What it does |
|---|---|---|
| `space k` | `:hover` | Show docs for item under cursor |
| `space c` | `:toggle-comments` | Comment/uncomment selections |
| `space C` | `:toggle-block-comments` | Block comment/uncomment selections |
| `space alt+c` | `:toggle-line-comments` | Line comment/uncomment selections |
| `space h` | `:select-references-to-symbol-under-cursor` | Select symbol references |
| `space r` | `:rename-symbol` | Rename symbol |
| `space s` | `:symbol-picker` | Open symbol picker |
| `space S` | `:workspace-symbol-picker` | Open workspace symbol picker |
| `space d` | `:diagnostics-picker` | Open diagnostic picker |
| `space D` | `:workspace-diagnostics-picker` | Open workspace diagnostic picker |
| `space a` | `:code-action` | Perform code action |
| `space A` | `:lsp-workspace-command` | Pick a command the language servers offer for the workspace |
| `space f` | `:file-picker` | Open file picker |
| `space b` | `:buffer-picker` | Open buffer picker |
| `space F` | `:file-picker-in-current-buffer-directory` | Open file picker at current buffer's directory |
| `space e` | `:file-explorer` | Open file explorer in workspace root |
| `space t` | `:file-tree` | Show the file tree, focus it, or hide it |
| `space E` | `:file-explorer-in-current-buffer-directory` | Open file explorer at current buffer's directory |
| `space j` | `:jumplist-picker` | Open jumplist picker |
| `space '` | `:last-picker` | Open last picker |
| `space ?` | `:command-palette` | Open command palette |
| `space /` | `:global-search` | Global search in workspace folder |
| `space g` | `:changed-file-picker` | Open changed file picker |
| `space o` | `:recent-file-picker` | Open recently used file picker |
| `space G` | menu | see `space G` below |
| `space i` | menu | see `space i` below |
| `space w` | menu | see `space w` below |
| `space x` | menu | see `space x` below |
| `space y` | `:clipboard-yank` | Yank selections to clipboard |
| `space Y` | `:yank-main-selection-to-clipboard` | Yank main selection to clipboard |
| `space p` | `:clipboard-paste-after` | Paste clipboard after selections |
| `space P` | `:clipboard-paste-before` | Paste clipboard before selections |
| `space R` | `:clipboard-paste-replace` | Replace selections by clipboard content |

### Normal `ctrl+w n`

| Key | Command | What it does |
|---|---|---|
| `ctrl+w n s` | `:hsplit-new` | Horizontal bottom split scratch buffer |
| `ctrl+w n ctrl+s` | `:hsplit-new` | Horizontal bottom split scratch buffer |
| `ctrl+w n v` | `:vsplit-new` | Vertical right split scratch buffer |
| `ctrl+w n ctrl+v` | `:vsplit-new` | Vertical right split scratch buffer |

### Normal `space G`

| Key | Command | What it does |
|---|---|---|
| `space G l` | `:debug-start` | Launch debug target |
| `space G b` | `:toggle-breakpoint` | Toggle breakpoint |
| `space G c` | `:debug-continue` | Continue program execution |
| `space G h` | `:debug-pause` | Pause program execution |
| `space G n` | `:debug-next` | Step to next |
| `space G i` | `:debug-step-in` | Step in |
| `space G o` | `:debug-step-out` | Step out |
| `space G t` | `:debug-stop` | End debug session |
| `space G v` | `:debug-variables` | List variables |
| `space G f` | `:debug-frames` | Switch stack frame |
| `space G e` | `:debug-eval` | Evaluate the selection |
| `space G r` | `:debug-restart` | Restart debugging session |
| `space G s` | `:debug-threads` | Switch current thread |
| `space G B` | `:debug-breakpoints` | List the breakpoints in open files |
| `space G T` | `:debug-test` | Debug the test around the cursor |
| `space G ctrl+c` | `:debug-edit-condition` | Edit breakpoint condition on current line |
| `space G ctrl+l` | `:debug-edit-log` | Edit breakpoint log message on current line |

### Normal `space i`

| Key | Command | What it does |
|---|---|---|
| `space i i` | `:prompt agent` | Write a prompt for the coding agent |
| `space i s` | `:prompt agent-selection` | Write a prompt for the coding agent, given the selections or the file |
| `space i o` | `:agent` | Show the coding agent's pane, starting the agent |
| `space i p` | `:agent-pick` | Pick the coding agent |
| `space i m` | `:agent-mode` | Pick the coding agent's mode |
| `space i /` | `:agent-commands` | Pick one of the coding agent's slash commands |
| `space i h` | `:agent-sessions` | Continue an earlier session of the coding agent |
| `space i ,` | `:agent-set` | Change a setting of the coding agent, such as its model |
| `space i c` | `:agent-cancel` | Stop the coding agent's prompt |
| `space i q` | `:agent-stop` | Stop the coding agent |

### Normal `space w`

The same as `ctrl+w` in normal mode.

### Normal `space x`

| Key | Command | What it does |
|---|---|---|
| `space x x` | `:prompt run` | Run a shell command, its output streaming into a window below |
| `space x r` | `:run` | Run the last command again |
| `space x s` | `:run-stop` | Stop the running command |
| `space x t` | `:prompt terminal` | Run a command in a terminal below |
| `space x T` | `:terminal` | Open your shell in a terminal below |
| `space x !` | `:prompt run-shell-command` | Run a shell command and show what it prints |

## Select mode

Every key of normal mode works here too, except for these:

| Key | Command | What it does |
|---|---|---|
| `v` | `:normal-mode` | Enter normal mode |
| `n` | `:extend-search-next` | Add next search match to selection |
| `N` | `:extend-search-prev` | Add previous search match to selection |
| `esc` | `:normal-mode` | Enter normal mode |

## Insert mode

Keys that are not bound here type themselves.

| Key | Command | What it does |
|---|---|---|
| `esc` | `:normal-mode` | Enter normal mode |
| `backspace` | `:delete-char-backward` | Delete previous char |
| `enter` | `:insert-newline` | Insert newline char |
| `tab` | `:smart-tab` | Insert tab if all cursors have all whitespace to their left |
| `ctrl+r` | `:insert-register` | Insert register |
| `ctrl+x` | `:completion` | Invoke completion popup |
| `ctrl+space` | `:completion` | Invoke completion popup |
| `ctrl+s` | `:commit-undo-checkpoint` | Commit changes to new checkpoint |
| `ctrl+w` | `:delete-word-backward` | Delete previous word |
| `alt+backspace` | `:delete-word-backward` | Delete previous word |
| `alt+d` | `:delete-word-forward` | Delete next word |
| `alt+delete` | `:delete-word-forward` | Delete next word |
| `ctrl+u` | `:kill-to-line-start` | Delete till start of line |
| `ctrl+k` | `:kill-to-line-end` | Delete till end of line |
| `ctrl+h` | `:delete-char-backward` | Delete previous char |
| `shift+backspace` | `:delete-char-backward` | Delete previous char |
| `ctrl+d` | `:delete-char-forward` | Delete next char |
| `delete` | `:delete-char-forward` | Delete next char |
| `ctrl+j` | `:insert-newline` | Insert newline char |
| `shift+tab` | `:insert-tab` | Insert tab char |
| `up` | `:move-visual-line-up` | Move up |
| `down` | `:move-visual-line-down` | Move down |
| `left` | `:move-char-left` | Move left |
| `right` | `:move-char-right` | Move right |
| `home` | `:goto-line-start` | Goto line start |
| `end` | `:goto-line-end-newline` | Goto newline at line end |
| `pgup` | `:page-up` | Move page up |
| `pgdown` | `:page-down` | Move page down |

## Commands without a key

These run as `:` commands, or from a key of your own ([Key bindings](/bindings)).

| Command | What it does |
|---|---|
| `:code-lens` | Run a code lens on the line |
| `:extend-to-line-bounds` | Extend selection to line bounds |
| `:half-page-down` | Move half page down |
| `:half-page-up` | Move half page up |
| `:leave-mode` | Leave a plugin's mode |
| `:page-cursor-down` | Move page and cursor down |
| `:page-cursor-up` | Move page and cursor up |
