---
title: "Keys"
description: "Every key hang binds by default, mode by mode and menu by menu."
---

<!-- Generated from hang's keymaps by go run ./tools/docgen. Do not edit. -->

# Keys

These are hang's default keys, generated from its keymaps. A key that
opens a menu (a submap) leads to its own table below; press it and wait
to see the menu in hang too. Counts go before a key (`3w`), and
`"` and a register name before a key that yanks, pastes or records.
[Key bindings](/bindings) shows how to change them.

## Normal mode

| Key | Command | What it does |
|---|---|---|
| `h` | `move_char_left` | Move left |
| `left` | `move_char_left` | Move left |
| `l` | `move_char_right` | Move right |
| `right` | `move_char_right` | Move right |
| `j` | `move_visual_line_down` | Move down |
| `down` | `move_visual_line_down` | Move down |
| `k` | `move_visual_line_up` | Move up |
| `up` | `move_visual_line_up` | Move up |
| `w` | `move_next_word_start` | Move to start of next word |
| `b` | `move_prev_word_start` | Move to start of previous word |
| `e` | `move_next_word_end` | Move to end of next word |
| `W` | `move_next_long_word_start` | Move to start of next WORD |
| `B` | `move_prev_long_word_start` | Move to start of previous WORD |
| `E` | `move_next_long_word_end` | Move to end of next WORD |
| `t` | `find_till_char` | Move till next occurrence of char |
| `f` | `find_next_char` | Move to next occurrence of char |
| `T` | `till_prev_char` | Move till previous occurrence of char |
| `F` | `find_prev_char` | Move to previous occurrence of char |
| `home` | `goto_line_start` | Goto line start |
| `end` | `goto_line_end` | Goto line end |
| `g` | menu | see `g` below |
| `m` | menu | see `m` below |
| `alt+o` | `expand_selection` | Expand selection to parent syntax node |
| `alt+up` | `expand_selection` | Expand selection to parent syntax node |
| `alt+i` | `shrink_selection` | Shrink selection to previously expanded syntax node |
| `alt+down` | `shrink_selection` | Shrink selection to previously expanded syntax node |
| `alt+n` | `select_next_sibling` | Select next sibling in the syntax tree |
| `alt+right` | `select_next_sibling` | Select next sibling in the syntax tree |
| `alt+p` | `select_prev_sibling` | Select previous sibling in the syntax tree |
| `alt+left` | `select_prev_sibling` | Select previous sibling in the syntax tree |
| `]` | menu | see `]` below |
| `[` | menu | see `[` below |
| `ctrl+w` | menu | see `ctrl+w` below |
| `ctrl+b` | `page_up` | Move page up |
| `pgup` | `page_up` | Move page up |
| `ctrl+f` | `page_down` | Move page down |
| `pgdown` | `page_down` | Move page down |
| `ctrl+u` | `page_cursor_half_up` | Move page and cursor half up |
| `ctrl+d` | `page_cursor_half_down` | Move page and cursor half down |
| `z` | menu | see `z` below |
| `Z` | menu | see `Z` below |
| `>` | `indent` | Indent selection |
| `<` | `unindent` | Unindent selection |
| `=` | `format_selections` | Format selection |
| `i` | `insert_mode` | Insert before selection |
| `a` | `append_mode` | Append after selection |
| `I` | `insert_at_line_start` | Insert at start of line |
| `A` | `insert_at_line_end` | Insert at end of line |
| `o` | `open_below` | Open new line below selection |
| `O` | `open_above` | Open new line above selection |
| `v` | `select_mode` | Enter selection extend mode |
| `d` | `delete_selection` | Delete selection |
| `c` | `change_selection` | Change selection |
| `y` | `yank` | Yank selection |
| `p` | `paste_after` | Paste after selection |
| `P` | `paste_before` | Paste before selection |
| `u` | `undo` | Undo change |
| `U` | `redo` | Redo change |
| `alt+u` | `earlier` | Move backward in history |
| `ctrl+c` | `toggle_comments` | Comment/uncomment selections |
| `alt+.` | `repeat_last_motion` | Repeat last motion |
| `ctrl+z` | `suspend` | Suspend and return to shell |
| `\|` | `shell_pipe` | Pipe selections through shell command |
| `alt+\|` | `shell_pipe_to` | Pipe selections into shell command ignoring output |
| `!` | `shell_insert_output` | Insert shell command output before selections |
| `alt+!` | `shell_append_output` | Append shell command output after selections |
| `$` | `shell_keep_pipe` | Filter selections with shell predicate |
| `alt+U` | `later` | Move forward in history |
| `x` | `extend_line_below` | Select current line, if already selected, extend to next line |
| `;` | `collapse_selection` | Collapse selection into single cursor |
| `alt+;` | `flip_selections` | Flip selection cursor and anchor |
| `,` | `keep_primary_selection` | Keep primary selection |
| `%` | `select_all` | Select whole document |
| `~` | `switch_case` | Switch (toggle) case |
| `K` | `keep_selections` | Keep selections matching regex |
| `ctrl+a` | `increment` | Increment item under cursor |
| `ctrl+x` | `decrement` | Decrement item under cursor |
| `alt+K` | `remove_selections` | Remove selections matching regex |
| `J` | `join_selections` | Join lines inside selection |
| `alt+J` | `join_selections_space` | Join lines inside selection and select spaces |
| `alt+,` | `remove_primary_selection` | Remove primary selection |
| `&` | `align_selections` | Align selections in column |
| `_` | `trim_selections` | Trim whitespace from selections |
| `(` | `rotate_selections_backward` | Rotate selections backward |
| `)` | `rotate_selections_forward` | Rotate selections forward |
| `alt+(` | `rotate_selection_contents_backward` | Rotate selections contents backward |
| `alt+)` | `rotate_selection_contents_forward` | Rotate selection contents forward |
| `alt+:` | `ensure_selections_forward` | Ensure all selections face forward |
| `alt+-` | `merge_selections` | Merge selections |
| `alt+_` | `merge_consecutive_selections` | Merge consecutive selections |
| `X` | `extend_line_above` | Select current line, if already selected, extend to previous line |
| `alt+x` | `shrink_to_line_bounds` | Shrink selection to line bounds |
| `` ` `` | `switch_to_lowercase` | Switch to lowercase |
| `` alt+` `` | `switch_to_uppercase` | Switch to uppercase |
| `alt+d` | `delete_selection_noyank` | Delete selection without yanking |
| `alt+c` | `change_selection_noyank` | Change selection without yanking |
| `r` | `replace` | Replace with new char |
| `esc` | `normal_mode` | Enter normal mode |
| `:` | `command_mode` | Enter command mode |
| `/` | `search` | Search for regex pattern |
| `?` | `rsearch` | Reverse search for regex pattern |
| `n` | `search_next` | Select next search match |
| `G` | `goto_line` | Goto line |
| `C` | `copy_selection_on_next_line` | Copy selection on next line |
| `alt+C` | `copy_selection_on_prev_line` | Copy selection on previous line |
| `ctrl+o` | `jump_backward` | Jump backward on jumplist |
| `ctrl+i` | `jump_forward` | Jump forward on jumplist |
| `tab` | `jump_forward` | Jump forward on jumplist |
| `ctrl+s` | `save_selection` | Save current selection to jumplist |
| `N` | `search_prev` | Select previous search match |
| `*` | `search_selection_detect_word_boundaries` | Use current selection as the search pattern, automatically wrapping with `\b` on word boundaries |
| `alt+*` | `search_selection` | Use current selection as search pattern |
| `s` | `select_regex` | Select all regex matches inside selections |
| `S` | `split_selection` | Split selections on regex matches |
| `alt+s` | `split_selection_on_newline` | Split selection on newlines |
| `Q` | `record_macro` | Record macro |
| `q` | `replay_macro` | Replay macro |
| `R` | `replace_with_yanked` | Replace with yanked text |
| `space` | menu | see `space` below |
| `ctrl+space` | `insert_completion` | Insert before selection and invoke completion popup |

### Normal `g`

| Key | Command | What it does |
|---|---|---|
| `g g` | `goto_file_start` | Goto line number <n> else file start |
| `g e` | `goto_last_line` | Goto last line |
| `g h` | `goto_line_start` | Goto line start |
| `g l` | `goto_line_end` | Goto line end |
| `g s` | `goto_first_nonwhitespace` | Goto first non-blank in line |
| `g d` | `goto_definition` | Goto definition |
| `g f` | `goto_file` | Goto files/URLs in selections |
| `g D` | `goto_declaration` | Goto declaration |
| `g y` | `goto_type_definition` | Goto type definition |
| `g i` | `goto_implementation` | Goto implementation |
| `g r` | `goto_reference` | Goto references |
| `g n` | `goto_next_buffer` | Goto next buffer |
| `g p` | `goto_previous_buffer` | Goto previous buffer |
| `g ]` | `goto_next_buffer` | Goto next buffer |
| `g [` | `goto_previous_buffer` | Goto previous buffer |
| `g \|` | `goto_column` | Goto column |
| `g t` | `goto_window_top` | Goto window top |
| `g c` | `goto_window_center` | Goto window center |
| `g b` | `goto_window_bottom` | Goto window bottom |
| `g .` | `goto_last_modification` | Goto last modification |
| `g a` | `goto_last_accessed_file` | Goto last accessed file |
| `g w` | `goto_word` | Jump to a two-character label |
| `g m` | `goto_last_modified_file` | Goto last modified file |
| `g k` | `move_line_up` | Move up |
| `g j` | `move_line_down` | Move down |

### Normal `m`

| Key | Command | What it does |
|---|---|---|
| `m m` | `match_brackets` | Goto matching bracket |
| `m i` | `select_textobject_inner` | Select inside object |
| `m a` | `select_textobject_around` | Select around object |
| `m s` | `surround_add` | Surround add |
| `m r` | `surround_replace` | Surround replace |
| `m d` | `surround_delete` | Surround delete |

### Normal `]`

| Key | Command | What it does |
|---|---|---|
| `] g` | `goto_next_change` | Goto next change |
| `] f` | `goto_next_function` | Goto next function |
| `] t` | `goto_next_class` | Goto next type definition |
| `] T` | `goto_next_test` | Goto next test |
| `] G` | `goto_last_change` | Goto last change |
| `] d` | `goto_next_diag` | Goto next diagnostic |
| `] D` | `goto_last_diag` | Goto last diagnostic |
| `] p` | `goto_next_paragraph` | Goto next paragraph |
| `] space` | `add_newline_below` | Add newline below |

### Normal `[`

| Key | Command | What it does |
|---|---|---|
| `[ d` | `goto_prev_diag` | Goto previous diagnostic |
| `[ D` | `goto_first_diag` | Goto first diagnostic |
| `[ g` | `goto_prev_change` | Goto previous change |
| `[ f` | `goto_prev_function` | Goto previous function |
| `[ t` | `goto_prev_class` | Goto previous type definition |
| `[ T` | `goto_prev_test` | Goto previous test |
| `[ G` | `goto_first_change` | Goto first change |
| `[ space` | `add_newline_above` | Add newline above |
| `[ p` | `goto_prev_paragraph` | Goto previous paragraph |

### Normal `ctrl+w`

| Key | Command | What it does |
|---|---|---|
| `ctrl+w w` | `rotate_view` | Goto next window |
| `ctrl+w ctrl+w` | `rotate_view` | Goto next window |
| `ctrl+w s` | `hsplit` | Horizontal bottom split |
| `ctrl+w ctrl+s` | `hsplit` | Horizontal bottom split |
| `ctrl+w v` | `vsplit` | Vertical right split |
| `ctrl+w ctrl+v` | `vsplit` | Vertical right split |
| `ctrl+w q` | `wclose` | Close window |
| `ctrl+w ctrl+q` | `wclose` | Close window |
| `ctrl+w o` | `wonly` | Close windows except current |
| `ctrl+w ctrl+o` | `wonly` | Close windows except current |
| `ctrl+w h` | `jump_view_left` | Jump to left split |
| `ctrl+w ctrl+h` | `jump_view_left` | Jump to left split |
| `ctrl+w left` | `jump_view_left` | Jump to left split |
| `ctrl+w j` | `jump_view_down` | Jump to split below |
| `ctrl+w ctrl+j` | `jump_view_down` | Jump to split below |
| `ctrl+w down` | `jump_view_down` | Jump to split below |
| `ctrl+w k` | `jump_view_up` | Jump to split above |
| `ctrl+w ctrl+k` | `jump_view_up` | Jump to split above |
| `ctrl+w up` | `jump_view_up` | Jump to split above |
| `ctrl+w l` | `jump_view_right` | Jump to right split |
| `ctrl+w ctrl+l` | `jump_view_right` | Jump to right split |
| `ctrl+w right` | `jump_view_right` | Jump to right split |
| `ctrl+w H` | `swap_view_left` | Swap with left split |
| `ctrl+w J` | `swap_view_down` | Swap with split below |
| `ctrl+w K` | `swap_view_up` | Swap with split above |
| `ctrl+w L` | `swap_view_right` | Swap with right split |
| `ctrl+w t` | `transpose_view` | Transpose splits |
| `ctrl+w ctrl+t` | `transpose_view` | Transpose splits |
| `ctrl+w >` | `grow_view_width` | Widen the window by a column |
| `ctrl+w <` | `shrink_view_width` | Narrow the window by a column |
| `ctrl+w +` | `grow_view_height` | Heighten the window by a row |
| `ctrl+w -` | `shrink_view_height` | Lower the window by a row |
| `ctrl+w =` | `equalize_views` | Make all windows the same size |
| `ctrl+w f` | `goto_file_hsplit` | Goto files in selections (hsplit) |
| `ctrl+w F` | `goto_file_vsplit` | Goto files in selections (vsplit) |
| `ctrl+w n` | menu | see `ctrl+w n` below |

### Normal `z`

| Key | Command | What it does |
|---|---|---|
| `z z` | `align_view_center` | Align view center |
| `z c` | `align_view_center` | Align view center |
| `z a` | `toggle_fold` | Fold or unfold the block at the cursor |
| `z R` | `open_all_folds` | Unfold every fold |
| `z M` | `close_all_folds` | Fold every outermost block |
| `z t` | `align_view_top` | Align view top |
| `z b` | `align_view_bottom` | Align view bottom |
| `z m` | `align_view_middle` | Align view middle |
| `z k` | `scroll_up` | Scroll view up |
| `z up` | `scroll_up` | Scroll view up |
| `z j` | `scroll_down` | Scroll view down |
| `z down` | `scroll_down` | Scroll view down |
| `z ctrl+b` | `page_up` | Move page up |
| `z pgup` | `page_up` | Move page up |
| `z ctrl+f` | `page_down` | Move page down |
| `z pgdown` | `page_down` | Move page down |
| `z ctrl+u` | `page_cursor_half_up` | Move page and cursor half up |
| `z backspace` | `page_cursor_half_up` | Move page and cursor half up |
| `z ctrl+d` | `page_cursor_half_down` | Move page and cursor half down |
| `z space` | `page_cursor_half_down` | Move page and cursor half down |
| `z /` | `search` | Search for regex pattern |
| `z ?` | `rsearch` | Reverse search for regex pattern |
| `z n` | `search_next` | Select next search match |
| `z N` | `search_prev` | Select previous search match |

### Normal `Z`

This menu stays open after a key, until `esc` or a key it does not have.

| Key | Command | What it does |
|---|---|---|
| `Z z` | `align_view_center` | Align view center |
| `Z c` | `align_view_center` | Align view center |
| `Z a` | `toggle_fold` | Fold or unfold the block at the cursor |
| `Z R` | `open_all_folds` | Unfold every fold |
| `Z M` | `close_all_folds` | Fold every outermost block |
| `Z t` | `align_view_top` | Align view top |
| `Z b` | `align_view_bottom` | Align view bottom |
| `Z m` | `align_view_middle` | Align view middle |
| `Z k` | `scroll_up` | Scroll view up |
| `Z up` | `scroll_up` | Scroll view up |
| `Z j` | `scroll_down` | Scroll view down |
| `Z down` | `scroll_down` | Scroll view down |
| `Z ctrl+b` | `page_up` | Move page up |
| `Z pgup` | `page_up` | Move page up |
| `Z ctrl+f` | `page_down` | Move page down |
| `Z pgdown` | `page_down` | Move page down |
| `Z ctrl+u` | `page_cursor_half_up` | Move page and cursor half up |
| `Z backspace` | `page_cursor_half_up` | Move page and cursor half up |
| `Z ctrl+d` | `page_cursor_half_down` | Move page and cursor half down |
| `Z space` | `page_cursor_half_down` | Move page and cursor half down |
| `Z /` | `search` | Search for regex pattern |
| `Z ?` | `rsearch` | Reverse search for regex pattern |
| `Z n` | `search_next` | Select next search match |
| `Z N` | `search_prev` | Select previous search match |

### Normal `space`

| Key | Command | What it does |
|---|---|---|
| `space k` | `hover` | Show docs for item under cursor |
| `space c` | `toggle_comments` | Comment/uncomment selections |
| `space C` | `toggle_block_comments` | Block comment/uncomment selections |
| `space alt+c` | `toggle_line_comments` | Line comment/uncomment selections |
| `space h` | `select_references_to_symbol_under_cursor` | Select symbol references |
| `space L` | `code_lens` | Run a code lens on the line |
| `space r` | `rename_symbol` | Rename symbol |
| `space s` | `symbol_picker` | Open symbol picker |
| `space S` | `workspace_symbol_picker` | Open workspace symbol picker |
| `space d` | `diagnostics_picker` | Open diagnostic picker |
| `space D` | `workspace_diagnostics_picker` | Open workspace diagnostic picker |
| `space a` | `code_action` | Perform code action |
| `space f` | `file_picker` | Open file picker |
| `space b` | `buffer_picker` | Open buffer picker |
| `space F` | `file_picker_in_current_buffer_directory` | Open file picker at current buffer's directory |
| `space e` | `file_explorer` | Open file explorer in workspace root |
| `space t` | `file_tree` | Show the file tree, focus it, or hide it |
| `space E` | `file_explorer_in_current_buffer_directory` | Open file explorer at current buffer's directory |
| `space j` | `jumplist_picker` | Open jumplist picker |
| `space '` | `last_picker` | Open last picker |
| `space ?` | `command_palette` | Open command palette |
| `space /` | `global_search` | Global search in workspace folder |
| `space g` | `changed_file_picker` | Open changed file picker |
| `space o` | `recent_file_picker` | Open recently used file picker |
| `space G` | menu | see `space G` below |
| `space i` | menu | see `space i` below |
| `space w` | menu | see `space w` below |
| `space y` | `yank_to_clipboard` | Yank selections to clipboard |
| `space Y` | `yank_main_selection_to_clipboard` | Yank main selection to clipboard |
| `space p` | `paste_clipboard_after` | Paste clipboard after selections |
| `space P` | `paste_clipboard_before` | Paste clipboard before selections |
| `space R` | `replace_selections_with_clipboard` | Replace selections by clipboard content |

### Normal `ctrl+w n`

| Key | Command | What it does |
|---|---|---|
| `ctrl+w n s` | `hsplit_new` | Horizontal bottom split scratch buffer |
| `ctrl+w n ctrl+s` | `hsplit_new` | Horizontal bottom split scratch buffer |
| `ctrl+w n v` | `vsplit_new` | Vertical right split scratch buffer |
| `ctrl+w n ctrl+v` | `vsplit_new` | Vertical right split scratch buffer |

### Normal `space G`

| Key | Command | What it does |
|---|---|---|
| `space G l` | `dap_launch` | Launch debug target |
| `space G b` | `toggle_breakpoint` | Toggle breakpoint |
| `space G c` | `dap_continue` | Continue program execution |
| `space G h` | `dap_pause` | Pause program execution |
| `space G n` | `dap_next` | Step to next |
| `space G i` | `dap_step_in` | Step in |
| `space G o` | `dap_step_out` | Step out |
| `space G t` | `dap_terminate` | End debug session |
| `space G v` | `dap_variables` | List variables |
| `space G f` | `dap_switch_stack_frame` | Switch stack frame |
| `space G e` | `dap_eval` | Evaluate the selection |
| `space G r` | `dap_restart` | Restart debugging session |
| `space G s` | `dap_switch_thread` | Switch current thread |
| `space G B` | `dap_breakpoints` | List the breakpoints in open files |
| `space G T` | `dap_test` | Debug the test around the cursor |
| `space G ctrl+c` | `dap_edit_condition` | Edit breakpoint condition on current line |
| `space G ctrl+l` | `dap_edit_log` | Edit breakpoint log message on current line |

### Normal `space i`

| Key | Command | What it does |
|---|---|---|
| `space i i` | `agent_prompt` | Write a prompt for the coding agent |
| `space i s` | `agent_prompt_selection` | Write a prompt for the coding agent, given the selections or the file |
| `space i o` | `agent_show` | Show the coding agent's pane, starting the agent |
| `space i p` | `agent_pick` | Pick the coding agent |
| `space i m` | `agent_mode` | Pick the coding agent's mode |
| `space i /` | `agent_commands` | Pick one of the coding agent's slash commands |
| `space i h` | `agent_sessions` | Continue an earlier session of the coding agent |
| `space i ,` | `agent_set` | Change a setting of the coding agent, such as its model |
| `space i c` | `agent_cancel` | Stop the coding agent's prompt |
| `space i q` | `agent_stop` | Stop the coding agent |

### Normal `space w`

The same as `ctrl+w` in normal mode.

## Select mode

Every key of normal mode works here too, except for these:

| Key | Command | What it does |
|---|---|---|
| `v` | `normal_mode` | Enter normal mode |
| `n` | `extend_search_next` | Add next search match to selection |
| `N` | `extend_search_prev` | Add previous search match to selection |
| `esc` | `normal_mode` | Enter normal mode |

## Insert mode

Keys that are not bound here type themselves.

| Key | Command | What it does |
|---|---|---|
| `esc` | `normal_mode` | Enter normal mode |
| `backspace` | `delete_char_backward` | Delete previous char |
| `enter` | `insert_newline` | Insert newline char |
| `tab` | `smart_tab` | Insert tab if all cursors have all whitespace to their left |
| `ctrl+r` | `insert_register` | Insert register |
| `ctrl+x` | `completion` | Invoke completion popup |
| `ctrl+space` | `completion` | Invoke completion popup |
| `ctrl+s` | `commit_undo_checkpoint` | Commit changes to new checkpoint |
| `ctrl+w` | `delete_word_backward` | Delete previous word |
| `alt+backspace` | `delete_word_backward` | Delete previous word |
| `alt+d` | `delete_word_forward` | Delete next word |
| `alt+delete` | `delete_word_forward` | Delete next word |
| `ctrl+u` | `kill_to_line_start` | Delete till start of line |
| `ctrl+k` | `kill_to_line_end` | Delete till end of line |
| `ctrl+h` | `delete_char_backward` | Delete previous char |
| `shift+backspace` | `delete_char_backward` | Delete previous char |
| `ctrl+d` | `delete_char_forward` | Delete next char |
| `delete` | `delete_char_forward` | Delete next char |
| `ctrl+j` | `insert_newline` | Insert newline char |
| `shift+tab` | `insert_tab` | Insert tab char |
| `up` | `move_visual_line_up` | Move up |
| `down` | `move_visual_line_down` | Move down |
| `left` | `move_char_left` | Move left |
| `right` | `move_char_right` | Move right |
| `home` | `goto_line_start` | Goto line start |
| `end` | `goto_line_end_newline` | Goto newline at line end |
| `pgup` | `page_up` | Move page up |
| `pgdown` | `page_down` | Move page down |
