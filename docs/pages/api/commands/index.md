---
title: hang.commands
description: Every built-in command of the hang editor, as a type to bind keys to.
---

# Module `hang.commands`

```zirric
import hang.commands
```

|            |                                                                                                  |
| ---------- | ------------------------------------------------------------------------------------------------ |
| **Module** | `hang.commands`                                                                                  |
| **Source** | [`commands/commands.zirr`](https://github.com/hang-editor/hang/blob/main/commands/commands.zirr) |

A type is named after its command (`buffer-next` is [`BufferNext`](#buffernext), `:write!` is [`WriteForce`](#writeforce)) and carries [`@hang.Command`](../hang/index.md#command) with the command's name. Its fields are the command's arguments, all strings; `""` leaves an optional one out. [Key bindings](/bindings) shows how to bind them, and [Commands](/commands) and [Keys](/keys) say what each one does.

## Dependencies

- [`hang`](../hang/index.md)
  - `arrays`
  - `json`
  - `math`
  - `strings`

---

## Contents

- **Data** — [`AddNewlineAbove`](#addnewlineabove), [`AddNewlineBelow`](#addnewlinebelow), [`Agent`](#agent), [`AgentCancel`](#agentcancel), [`AgentCommands`](#agentcommands), [`AgentMode`](#agentmode), [`AgentPick`](#agentpick), [`AgentSelection`](#agentselection), [`AgentSessions`](#agentsessions), [`AgentSet`](#agentset), [`AgentStop`](#agentstop), [`AlignSelections`](#alignselections), [`AlignViewBottom`](#alignviewbottom), [`AlignViewCenter`](#alignviewcenter), [`AlignViewMiddle`](#alignviewmiddle), [`AlignViewTop`](#alignviewtop), [`AppendMode`](#appendmode), [`AppendOutput`](#appendoutput), [`BufferClose`](#bufferclose), [`BufferCloseAll`](#buffercloseall), [`BufferCloseAllForce`](#buffercloseallforce), [`BufferCloseForce`](#buffercloseforce), [`BufferCloseOthers`](#buffercloseothers), [`BufferCloseOthersForce`](#buffercloseothersforce), [`BufferNext`](#buffernext), [`BufferPicker`](#bufferpicker), [`BufferPrevious`](#bufferprevious), [`ChangeCurrentDirectory`](#changecurrentdirectory), [`ChangeSelection`](#changeselection), [`ChangeSelectionNoyank`](#changeselectionnoyank), [`ChangedFilePicker`](#changedfilepicker), [`CharacterInfo`](#characterinfo), [`ClearRegister`](#clearregister), [`ClipboardPasteAfter`](#clipboardpasteafter), [`ClipboardPasteBefore`](#clipboardpastebefore), [`ClipboardPasteReplace`](#clipboardpastereplace), [`ClipboardYank`](#clipboardyank), [`ClipboardYankJoin`](#clipboardyankjoin), [`CloseAllFolds`](#closeallfolds), [`CodeAction`](#codeaction), [`CodeLens`](#codelens), [`CollapseSelection`](#collapseselection), [`ColorPresentation`](#colorpresentation), [`CommandMode`](#commandmode), [`CommandPalette`](#commandpalette), [`Commit`](#commit), [`CommitUndoCheckpoint`](#commitundocheckpoint), [`Completion`](#completion), [`ConfigError`](#configerror), [`ConfigOpen`](#configopen), [`ConfigReload`](#configreload), [`CopilotSignIn`](#copilotsignin), [`CopilotSignOut`](#copilotsignout), [`CopySelectionOnNextLine`](#copyselectiononnextline), [`CopySelectionOnPrevLine`](#copyselectiononprevline), [`Cquit`](#cquit), [`CquitForce`](#cquitforce), [`DebugBreakpoints`](#debugbreakpoints), [`DebugCondition`](#debugcondition), [`DebugContinue`](#debugcontinue), [`DebugEditCondition`](#debugeditcondition), [`DebugEditLog`](#debugeditlog), [`DebugEval`](#debugeval), [`DebugExceptions`](#debugexceptions), [`DebugFrames`](#debugframes), [`DebugHits`](#debughits), [`DebugLog`](#debuglog), [`DebugNext`](#debugnext), [`DebugPause`](#debugpause), [`DebugRestart`](#debugrestart), [`DebugStart`](#debugstart), [`DebugStepIn`](#debugstepin), [`DebugStepOut`](#debugstepout), [`DebugStop`](#debugstop), [`DebugTest`](#debugtest), [`DebugThreads`](#debugthreads), [`DebugUnwatch`](#debugunwatch), [`DebugVariables`](#debugvariables), [`DebugWatch`](#debugwatch), [`Decrement`](#decrement), [`Delete`](#delete), [`DeleteCharBackward`](#deletecharbackward), [`DeleteCharForward`](#deletecharforward), [`DeleteForce`](#deleteforce), [`DeleteSelection`](#deleteselection), [`DeleteSelectionNoyank`](#deleteselectionnoyank), [`DeleteWordBackward`](#deletewordbackward), [`DeleteWordForward`](#deletewordforward), [`DiagnosticsPicker`](#diagnosticspicker), [`Earlier`](#earlier), [`Echo`](#echo), [`Encoding`](#encoding), [`EnsureSelectionsForward`](#ensureselectionsforward), [`EqualizeViews`](#equalizeviews), [`ExpandSelection`](#expandselection), [`ExtendLineAbove`](#extendlineabove), [`ExtendLineBelow`](#extendlinebelow), [`ExtendSearchNext`](#extendsearchnext), [`ExtendSearchPrev`](#extendsearchprev), [`ExtendToLineBounds`](#extendtolinebounds), [`FileExplorer`](#fileexplorer), [`FileExplorerInCurrentBufferDirectory`](#fileexplorerincurrentbufferdirectory), [`FilePicker`](#filepicker), [`FilePickerInCurrentBufferDirectory`](#filepickerincurrentbufferdirectory), [`FileTree`](#filetree), [`FindNextChar`](#findnextchar), [`FindPrevChar`](#findprevchar), [`FindTillChar`](#findtillchar), [`FlipSelections`](#flipselections), [`Format`](#format), [`FormatSelections`](#formatselections), [`GetOption`](#getoption), [`GlobalSearch`](#globalsearch), [`Goto`](#goto), [`GotoColumn`](#gotocolumn), [`GotoDeclaration`](#gotodeclaration), [`GotoDefinition`](#gotodefinition), [`GotoFile`](#gotofile), [`GotoFileHsplit`](#gotofilehsplit), [`GotoFileStart`](#gotofilestart), [`GotoFileVsplit`](#gotofilevsplit), [`GotoFirstChange`](#gotofirstchange), [`GotoFirstDiag`](#gotofirstdiag), [`GotoFirstNonwhitespace`](#gotofirstnonwhitespace), [`GotoImplementation`](#gotoimplementation), [`GotoLastAccessedFile`](#gotolastaccessedfile), [`GotoLastChange`](#gotolastchange), [`GotoLastDiag`](#gotolastdiag), [`GotoLastLine`](#gotolastline), [`GotoLastModification`](#gotolastmodification), [`GotoLastModifiedFile`](#gotolastmodifiedfile), [`GotoLine`](#gotoline), [`GotoLineEnd`](#gotolineend), [`GotoLineEndNewline`](#gotolineendnewline), [`GotoLineStart`](#gotolinestart), [`GotoNextChange`](#gotonextchange), [`GotoNextClass`](#gotonextclass), [`GotoNextDiag`](#gotonextdiag), [`GotoNextFunction`](#gotonextfunction), [`GotoNextParagraph`](#gotonextparagraph), [`GotoNextTest`](#gotonexttest), [`GotoPrevChange`](#gotoprevchange), [`GotoPrevClass`](#gotoprevclass), [`GotoPrevDiag`](#gotoprevdiag), [`GotoPrevFunction`](#gotoprevfunction), [`GotoPrevParagraph`](#gotoprevparagraph), [`GotoPrevTest`](#gotoprevtest), [`GotoReference`](#gotoreference), [`GotoTypeDefinition`](#gototypedefinition), [`GotoWindowBottom`](#gotowindowbottom), [`GotoWindowCenter`](#gotowindowcenter), [`GotoWindowTop`](#gotowindowtop), [`GotoWord`](#gotoword), [`GrowViewHeight`](#growviewheight), [`GrowViewWidth`](#growviewwidth), [`HalfPageDown`](#halfpagedown), [`HalfPageUp`](#halfpageup), [`HighlightName`](#highlightname), [`Hover`](#hover), [`Hsplit`](#hsplit), [`HsplitNew`](#hsplitnew), [`IncomingCalls`](#incomingcalls), [`Increment`](#increment), [`Indent`](#indent), [`IndentStyle`](#indentstyle), [`InlayHints`](#inlayhints), [`InsertAtLineEnd`](#insertatlineend), [`InsertAtLineStart`](#insertatlinestart), [`InsertCompletion`](#insertcompletion), [`InsertMode`](#insertmode), [`InsertNewline`](#insertnewline), [`InsertOutput`](#insertoutput), [`InsertRegister`](#insertregister), [`InsertTab`](#inserttab), [`JoinSelections`](#joinselections), [`JoinSelectionsSpace`](#joinselectionsspace), [`JumpBackward`](#jumpbackward), [`JumpForward`](#jumpforward), [`JumpViewDown`](#jumpviewdown), [`JumpViewLeft`](#jumpviewleft), [`JumpViewRight`](#jumpviewright), [`JumpViewUp`](#jumpviewup), [`JumplistClear`](#jumplistclear), [`JumplistPicker`](#jumplistpicker), [`KeepPrimarySelection`](#keepprimaryselection), [`KeepSelections`](#keepselections), [`KillToLineEnd`](#killtolineend), [`KillToLineStart`](#killtolinestart), [`LastPicker`](#lastpicker), [`Later`](#later), [`LeaveMode`](#leavemode), [`LineEnding`](#lineending), [`LogOpen`](#logopen), [`LspInfo`](#lspinfo), [`LspLog`](#lsplog), [`LspMoniker`](#lspmoniker), [`LspRestart`](#lsprestart), [`LspStop`](#lspstop), [`LspWorkspaceCommand`](#lspworkspacecommand), [`MatchBrackets`](#matchbrackets), [`MergeConsecutiveSelections`](#mergeconsecutiveselections), [`MergeSelections`](#mergeselections), [`Move`](#move), [`MoveCharLeft`](#movecharleft), [`MoveCharRight`](#movecharright), [`MoveLineDown`](#movelinedown), [`MoveLineUp`](#movelineup), [`MoveNextLongWordEnd`](#movenextlongwordend), [`MoveNextLongWordStart`](#movenextlongwordstart), [`MoveNextWordEnd`](#movenextwordend), [`MoveNextWordStart`](#movenextwordstart), [`MovePrevLongWordStart`](#moveprevlongwordstart), [`MovePrevWordStart`](#moveprevwordstart), [`MoveVisualLineDown`](#movevisuallinedown), [`MoveVisualLineUp`](#movevisuallineup), [`New`](#new), [`Noop`](#noop), [`NormalMode`](#normalmode), [`Open`](#open), [`OpenAbove`](#openabove), [`OpenAllFolds`](#openallfolds), [`OpenBelow`](#openbelow), [`OutgoingCalls`](#outgoingcalls), [`PageCursorDown`](#pagecursordown), [`PageCursorHalfDown`](#pagecursorhalfdown), [`PageCursorHalfUp`](#pagecursorhalfup), [`PageCursorUp`](#pagecursorup), [`PageDown`](#pagedown), [`PageUp`](#pageup), [`PasteAfter`](#pasteafter), [`PasteBefore`](#pastebefore), [`Pipe`](#pipe), [`PipeTo`](#pipeto), [`PrimaryClipboardPasteAfter`](#primaryclipboardpasteafter), [`PrimaryClipboardPasteBefore`](#primaryclipboardpastebefore), [`PrimaryClipboardPasteReplace`](#primaryclipboardpastereplace), [`PrimaryClipboardYank`](#primaryclipboardyank), [`PrimaryClipboardYankJoin`](#primaryclipboardyankjoin), [`Prompt`](#prompt), [`Quit`](#quit), [`QuitAll`](#quitall), [`QuitAllForce`](#quitallforce), [`QuitForce`](#quitforce), [`Read`](#read), [`RecentFilePicker`](#recentfilepicker), [`RecordMacro`](#recordmacro), [`Recover`](#recover), [`RecoverDiscard`](#recoverdiscard), [`Redo`](#redo), [`Redraw`](#redraw), [`Reflow`](#reflow), [`Reload`](#reload), [`ReloadAll`](#reloadall), [`RemovePrimarySelection`](#removeprimaryselection), [`RemoveSelections`](#removeselections), [`RenameSymbol`](#renamesymbol), [`ReopenEncoding`](#reopenencoding), [`RepeatLastInsert`](#repeatlastinsert), [`RepeatLastMotion`](#repeatlastmotion), [`Replace`](#replace), [`ReplaceAll`](#replaceall), [`ReplaceChar`](#replacechar), [`ReplaceWithYanked`](#replacewithyanked), [`ReplayMacro`](#replaymacro), [`ResetDiffChange`](#resetdiffchange), [`RotateSelectionContentsBackward`](#rotateselectioncontentsbackward), [`RotateSelectionContentsForward`](#rotateselectioncontentsforward), [`RotateSelectionsBackward`](#rotateselectionsbackward), [`RotateSelectionsForward`](#rotateselectionsforward), [`RotateView`](#rotateview), [`Rsearch`](#rsearch), [`Run`](#run), [`RunEof`](#runeof), [`RunInput`](#runinput), [`RunShellCommand`](#runshellcommand), [`RunStop`](#runstop), [`RustRunnables`](#rustrunnables), [`SaveSelection`](#saveselection), [`ScrollDown`](#scrolldown), [`ScrollUp`](#scrollup), [`Search`](#search), [`SearchNext`](#searchnext), [`SearchPrev`](#searchprev), [`SearchSelection`](#searchselection), [`SearchSelectionDetectWordBoundaries`](#searchselectiondetectwordboundaries), [`SelectAll`](#selectall), [`SelectMode`](#selectmode), [`SelectNextSibling`](#selectnextsibling), [`SelectPrevSibling`](#selectprevsibling), [`SelectReferencesToSymbolUnderCursor`](#selectreferencestosymbolundercursor), [`SelectRegex`](#selectregex), [`SelectTextobjectAround`](#selecttextobjectaround), [`SelectTextobjectInner`](#selecttextobjectinner), [`SessionRestore`](#sessionrestore), [`SetLanguage`](#setlanguage), [`SetOption`](#setoption), [`ShellAppendOutput`](#shellappendoutput), [`ShellInsertOutput`](#shellinsertoutput), [`ShellKeepPipe`](#shellkeeppipe), [`ShellPipe`](#shellpipe), [`ShellPipeTo`](#shellpipeto), [`ShowClipboardProvider`](#showclipboardprovider), [`ShowDirectory`](#showdirectory), [`ShrinkSelection`](#shrinkselection), [`ShrinkToLineBounds`](#shrinktolinebounds), [`ShrinkViewHeight`](#shrinkviewheight), [`ShrinkViewWidth`](#shrinkviewwidth), [`SmartTab`](#smarttab), [`Sort`](#sort), [`SplitSelection`](#splitselection), [`SplitSelectionOnNewline`](#splitselectiononnewline), [`StageHunk`](#stagehunk), [`Subtypes`](#subtypes), [`Supertypes`](#supertypes), [`SurroundAdd`](#surroundadd), [`SurroundDelete`](#surrounddelete), [`SurroundReplace`](#surroundreplace), [`Suspend`](#suspend), [`SwapViewDown`](#swapviewdown), [`SwapViewLeft`](#swapviewleft), [`SwapViewRight`](#swapviewright), [`SwapViewUp`](#swapviewup), [`SwitchCase`](#switchcase), [`SwitchToLowercase`](#switchtolowercase), [`SwitchToUppercase`](#switchtouppercase), [`SymbolPicker`](#symbolpicker), [`Terminal`](#terminal), [`Theme`](#theme), [`TillPrevChar`](#tillprevchar), [`ToggleBlockComments`](#toggleblockcomments), [`ToggleBreakpoint`](#togglebreakpoint), [`ToggleComments`](#togglecomments), [`ToggleFold`](#togglefold), [`ToggleLineComments`](#togglelinecomments), [`ToggleOption`](#toggleoption), [`TransposeView`](#transposeview), [`TrimSelections`](#trimselections), [`Tutor`](#tutor), [`Undo`](#undo), [`Unindent`](#unindent), [`UnstageHunk`](#unstagehunk), [`Update`](#update), [`Vsplit`](#vsplit), [`VsplitNew`](#vsplitnew), [`Wclose`](#wclose), [`Wonly`](#wonly), [`WorkspaceDiagnosticsPicker`](#workspacediagnosticspicker), [`WorkspaceSymbolPicker`](#workspacesymbolpicker), [`Write`](#write), [`WriteAll`](#writeall), [`WriteAllForce`](#writeallforce), [`WriteBufferClose`](#writebufferclose), [`WriteBufferCloseForce`](#writebuffercloseforce), [`WriteForce`](#writeforce), [`WriteQuit`](#writequit), [`WriteQuitAll`](#writequitall), [`WriteQuitAllForce`](#writequitallforce), [`WriteQuitForce`](#writequitforce), [`Yank`](#yank), [`YankDiagnostic`](#yankdiagnostic), [`YankJoin`](#yankjoin), [`YankMainSelectionToClipboard`](#yankmainselectiontoclipboard)

---

## Data

### `AddNewlineAbove` {#addnewlineabove}

<small>`commands/commands.zirr:718`</small>

```zirric
data AddNewlineAbove
```

Add newline above

---

### `AddNewlineBelow` {#addnewlinebelow}

<small>`commands/commands.zirr:722`</small>

```zirric
data AddNewlineBelow
```

Add newline below

---

### `Agent` {#agent}

<small>`commands/commands.zirr:455`</small>

```zirric
data Agent {
	prompt: String
}
```

Show the coding agent's pane, starting the agent if none runs, and send it the prompt. In the pane, insert mode types a prompt and enter sends it.

#### Fields

| Field    | Description |
| -------- | ----------- |
| `prompt` |             |

---

### `AgentCancel` {#agentcancel}

<small>`commands/commands.zirr:492`</small>

```zirric
data AgentCancel
```

Ask the agent to stop working on its prompt.

---

### `AgentCommands` {#agentcommands}

<small>`commands/commands.zirr:478`</small>

```zirric
data AgentCommands
```

List the agent's slash commands, such as /review; picking one starts an :agent prompt with it.

---

### `AgentMode` {#agentmode}

<small>`commands/commands.zirr:482`</small>

```zirric
data AgentMode {
	mode: String
}
```

Change the agent's way of working to a mode it offers, such as planning without changing files; without a mode, pick one.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `mode` |             |

---

### `AgentPick` {#agentpick}

<small>`commands/commands.zirr:488`</small>

```zirric
data AgentPick
```

Pick the agent :agent starts from those installed, and start it in place of the one running.

---

### `AgentSelection` {#agentselection}

<small>`commands/commands.zirr:461`</small>

```zirric
data AgentSelection {
	prompt: String
}
```

Send the prompt to the agent with the selected text, or the whole file when nothing is selected; without a prompt, the next one typed in the agent's pane takes them.

#### Fields

| Field    | Description |
| -------- | ----------- |
| `prompt` |             |

---

### `AgentSessions` {#agentsessions}

<small>`commands/commands.zirr:474`</small>

```zirric
data AgentSessions
```

List the agent's earlier sessions in this folder; picking one continues it in the pane, its conversation shown again.

---

### `AgentSet` {#agentset}

<small>`commands/commands.zirr:467`</small>

```zirric
data AgentSet {
	setting: String
	value: String
}
```

Change one of the agent's settings, such as its model; without a value, pick one, without a setting, pick the setting.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `setting` |             |
| `value`   |             |

---

### `AgentStop` {#agentstop}

<small>`commands/commands.zirr:496`</small>

```zirric
data AgentStop
```

Stop the agent; its pane stays.

---

### `AlignSelections` {#alignselections}

<small>`commands/commands.zirr:726`</small>

```zirric
data AlignSelections
```

Align selections in column

---

### `AlignViewBottom` {#alignviewbottom}

<small>`commands/commands.zirr:730`</small>

```zirric
data AlignViewBottom
```

Align view bottom

---

### `AlignViewCenter` {#alignviewcenter}

<small>`commands/commands.zirr:734`</small>

```zirric
data AlignViewCenter
```

Align view center

---

### `AlignViewMiddle` {#alignviewmiddle}

<small>`commands/commands.zirr:738`</small>

```zirric
data AlignViewMiddle
```

Align view middle

---

### `AlignViewTop` {#alignviewtop}

<small>`commands/commands.zirr:742`</small>

```zirric
data AlignViewTop
```

Align view top

---

### `AppendMode` {#appendmode}

<small>`commands/commands.zirr:746`</small>

```zirric
data AppendMode
```

Append after selection

---

### `AppendOutput` {#appendoutput}

<small>`commands/commands.zirr:433`</small>

```zirric
data AppendOutput {
	command: String
}
```

Insert what a shell command prints after the selections.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `BufferClose` {#bufferclose}

<small>`commands/commands.zirr:182`</small>

```zirric
data BufferClose
```

Close the buffer.

---

### `BufferCloseAll` {#buffercloseall}

<small>`commands/commands.zirr:198`</small>

```zirric
data BufferCloseAll
```

Close every buffer.

---

### `BufferCloseAllForce` {#buffercloseallforce}

<small>`commands/commands.zirr:202`</small>

```zirric
data BufferCloseAllForce
```

Close every buffer, dropping unsaved changes.

---

### `BufferCloseForce` {#buffercloseforce}

<small>`commands/commands.zirr:186`</small>

```zirric
data BufferCloseForce
```

Close the buffer, dropping unsaved changes.

---

### `BufferCloseOthers` {#buffercloseothers}

<small>`commands/commands.zirr:190`</small>

```zirric
data BufferCloseOthers
```

Close every other buffer.

---

### `BufferCloseOthersForce` {#buffercloseothersforce}

<small>`commands/commands.zirr:194`</small>

```zirric
data BufferCloseOthersForce
```

Close every other buffer, dropping unsaved changes.

---

### `BufferNext` {#buffernext}

<small>`commands/commands.zirr:174`</small>

```zirric
data BufferNext
```

Show the next buffer.

---

### `BufferPicker` {#bufferpicker}

<small>`commands/commands.zirr:750`</small>

```zirric
data BufferPicker
```

Open buffer picker

---

### `BufferPrevious` {#bufferprevious}

<small>`commands/commands.zirr:178`</small>

```zirric
data BufferPrevious
```

Show the previous buffer.

---

### `ChangeCurrentDirectory` {#changecurrentdirectory}

<small>`commands/commands.zirr:112`</small>

```zirric
data ChangeCurrentDirectory {
	path: String
}
```

Change the working folder.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `ChangeSelection` {#changeselection}

<small>`commands/commands.zirr:754`</small>

```zirric
data ChangeSelection
```

Change selection

---

### `ChangeSelectionNoyank` {#changeselectionnoyank}

<small>`commands/commands.zirr:758`</small>

```zirric
data ChangeSelectionNoyank
```

Change selection without yanking

---

### `ChangedFilePicker` {#changedfilepicker}

<small>`commands/commands.zirr:762`</small>

```zirric
data ChangedFilePicker
```

Open changed file picker

---

### `CharacterInfo` {#characterinfo}

<small>`commands/commands.zirr:301`</small>

```zirric
data CharacterInfo
```

Show the code points under the cursor.

---

### `ClearRegister` {#clearregister}

<small>`commands/commands.zirr:516`</small>

```zirric
data ClearRegister {
	name: String
}
```

Empty a register, or every one.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `ClipboardPasteAfter` {#clipboardpasteafter}

<small>`commands/commands.zirr:532`</small>

```zirric
data ClipboardPasteAfter
```

Paste the clipboard after the selections.

---

### `ClipboardPasteBefore` {#clipboardpastebefore}

<small>`commands/commands.zirr:536`</small>

```zirric
data ClipboardPasteBefore
```

Paste the clipboard before the selections.

---

### `ClipboardPasteReplace` {#clipboardpastereplace}

<small>`commands/commands.zirr:540`</small>

```zirric
data ClipboardPasteReplace
```

Replace the selections with the clipboard.

---

### `ClipboardYank` {#clipboardyank}

<small>`commands/commands.zirr:522`</small>

```zirric
data ClipboardYank
```

Yank the primary selection to the clipboard.

---

### `ClipboardYankJoin` {#clipboardyankjoin}

<small>`commands/commands.zirr:526`</small>

```zirric
data ClipboardYankJoin {
	separator: String
}
```

Yank the selections, joined, to the clipboard.

#### Fields

| Field       | Description |
| ----------- | ----------- |
| `separator` |             |

---

### `CloseAllFolds` {#closeallfolds}

<small>`commands/commands.zirr:766`</small>

```zirric
data CloseAllFolds
```

Fold every outermost block

---

### `CodeAction` {#codeaction}

<small>`commands/commands.zirr:770`</small>

```zirric
data CodeAction
```

Perform code action

---

### `CodeLens` {#codelens}

<small>`commands/commands.zirr:774`</small>

```zirric
data CodeLens
```

Run a code lens on the line

---

### `CollapseSelection` {#collapseselection}

<small>`commands/commands.zirr:778`</small>

```zirric
data CollapseSelection
```

Collapse selection into single cursor

---

### `ColorPresentation` {#colorpresentation}

<small>`commands/commands.zirr:639`</small>

```zirric
data ColorPresentation
```

Write the color under the cursor another way, chosen in a picker.

---

### `CommandMode` {#commandmode}

<small>`commands/commands.zirr:782`</small>

```zirric
data CommandMode
```

Enter command mode

---

### `CommandPalette` {#commandpalette}

<small>`commands/commands.zirr:786`</small>

```zirric
data CommandPalette
```

Open command palette

---

### `Commit` {#commit}

<small>`commands/commands.zirr:291`</small>

```zirric
data Commit {
	message: String
}
```

Commit what is staged: with the message, or in a buffer that commits when written.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `message` |             |

---

### `CommitUndoCheckpoint` {#commitundocheckpoint}

<small>`commands/commands.zirr:790`</small>

```zirric
data CommitUndoCheckpoint
```

Commit changes to new checkpoint

---

### `Completion` {#completion}

<small>`commands/commands.zirr:794`</small>

```zirric
data Completion
```

Invoke completion popup

---

### `ConfigError` {#configerror}

<small>`commands/commands.zirr:694`</small>

```zirric
data ConfigError
```

Show why the config did not load.

---

### `ConfigOpen` {#configopen}

<small>`commands/commands.zirr:686`</small>

```zirric
data ConfigOpen
```

Open the config, creating it if there is none.

---

### `ConfigReload` {#configreload}

<small>`commands/commands.zirr:690`</small>

```zirric
data ConfigReload
```

Load the config again.

---

### `CopilotSignIn` {#copilotsignin}

<small>`commands/commands.zirr:643`</small>

```zirric
data CopilotSignIn
```

Sign in to GitHub Copilot: copies a code and opens GitHub to enter it.

---

### `CopilotSignOut` {#copilotsignout}

<small>`commands/commands.zirr:647`</small>

```zirric
data CopilotSignOut
```

Sign out of GitHub Copilot.

---

### `CopySelectionOnNextLine` {#copyselectiononnextline}

<small>`commands/commands.zirr:798`</small>

```zirric
data CopySelectionOnNextLine
```

Copy selection on next line

---

### `CopySelectionOnPrevLine` {#copyselectiononprevline}

<small>`commands/commands.zirr:802`</small>

```zirric
data CopySelectionOnPrevLine
```

Copy selection on previous line

---

### `Cquit` {#cquit}

<small>`commands/commands.zirr:138`</small>

```zirric
data Cquit {
	code: String
}
```

Quit with an exit code (1 by default).

#### Fields

| Field  | Description |
| ------ | ----------- |
| `code` |             |

---

### `CquitForce` {#cquitforce}

<small>`commands/commands.zirr:144`</small>

```zirric
data CquitForce {
	code: String
}
```

Quit with an exit code, dropping unsaved changes.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `code` |             |

---

### `DebugBreakpoints` {#debugbreakpoints}

<small>`commands/commands.zirr:395`</small>

```zirric
data DebugBreakpoints
```

Pick a breakpoint of the open files, with what it waits for, and go to its line.

---

### `DebugCondition` {#debugcondition}

<small>`commands/commands.zirr:359`</small>

```zirric
data DebugCondition {
	condition: String
}
```

Make the breakpoint on each cursor's line, set where there is none, stop only when the condition holds; without one, always.

#### Fields

| Field       | Description |
| ----------- | ----------- |
| `condition` |             |

---

### `DebugContinue` {#debugcontinue}

<small>`commands/commands.zirr:323`</small>

```zirric
data DebugContinue
```

Let the stopped program run on, to the next breakpoint.

---

### `DebugEditCondition` {#debugeditcondition}

<small>`commands/commands.zirr:806`</small>

```zirric
data DebugEditCondition
```

Edit breakpoint condition on current line

---

### `DebugEditLog` {#debugeditlog}

<small>`commands/commands.zirr:810`</small>

```zirric
data DebugEditLog
```

Edit breakpoint log message on current line

---

### `DebugEval` {#debugeval}

<small>`commands/commands.zirr:409`</small>

```zirric
data DebugEval {
	expression: String
}
```

Evaluate the expression, or the selected text, in the stopped frame and show its value.

#### Fields

| Field        | Description |
| ------------ | ----------- |
| `expression` |             |

---

### `DebugExceptions` {#debugexceptions}

<small>`commands/commands.zirr:383`</small>

```zirric
data DebugExceptions {
	filters: String
}
```

Say which exceptions the program stops at; with filters (as the debugger names them), all or none, stop at those, in later sessions too.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `filters` |             |

---

### `DebugFrames` {#debugframes}

<small>`commands/commands.zirr:355`</small>

```zirric
data DebugFrames
```

Pick a frame of the stack to show and inspect with :debug-variables.

---

### `DebugHits` {#debughits}

<small>`commands/commands.zirr:403`</small>

```zirric
data DebugHits {
	count: String
}
```

Make the breakpoint on each cursor's line, set where there is none, stop only at the hits given, as the debugger reads them ("3", ">= 3"); without a count, at every hit.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `count` |             |

---

### `DebugLog` {#debuglog}

<small>`commands/commands.zirr:365`</small>

```zirric
data DebugLog {
	message: String
}
```

Make the breakpoint on each cursor's line log the message, its {expressions} filled in, instead of stopping; without one, stop again.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `message` |             |

---

### `DebugNext` {#debugnext}

<small>`commands/commands.zirr:327`</small>

```zirric
data DebugNext
```

Run the stopped program to the next line.

---

### `DebugPause` {#debugpause}

<small>`commands/commands.zirr:339`</small>

```zirric
data DebugPause
```

Stop the running program where it is.

---

### `DebugRestart` {#debugrestart}

<small>`commands/commands.zirr:343`</small>

```zirric
data DebugRestart
```

Debug the last program debugged again, ending its session if it still runs.

---

### `DebugStart` {#debugstart}

<small>`commands/commands.zirr:317`</small>

```zirric
data DebugStart {
	program: String
}
```

Debug the program, the shown file unless named, with the debugger configured for its kind of file; breakpoints are set first.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `program` |             |

---

### `DebugStepIn` {#debugstepin}

<small>`commands/commands.zirr:331`</small>

```zirric
data DebugStepIn
```

Step into the call on the stopped line.

---

### `DebugStepOut` {#debugstepout}

<small>`commands/commands.zirr:335`</small>

```zirric
data DebugStepOut
```

Run until the current function returns.

---

### `DebugStop` {#debugstop}

<small>`commands/commands.zirr:347`</small>

```zirric
data DebugStop
```

End the debug session and the program.

---

### `DebugTest` {#debugtest}

<small>`commands/commands.zirr:389`</small>

```zirric
data DebugTest {
	name: String
}
```

Debug one test, the one named or the test function around the cursor, with the debugger of the file shown, if it can run single tests (Delve can).

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `DebugThreads` {#debugthreads}

<small>`commands/commands.zirr:399`</small>

```zirric
data DebugThreads
```

Pick a thread of the stopped program to show; steps, continue and :debug-frames then act on it.

---

### `DebugUnwatch` {#debugunwatch}

<small>`commands/commands.zirr:377`</small>

```zirric
data DebugUnwatch {
	expression: String
}
```

Stop watching an expression, or every one.

#### Fields

| Field        | Description |
| ------------ | ----------- |
| `expression` |             |

---

### `DebugVariables` {#debugvariables}

<small>`commands/commands.zirr:351`</small>

```zirric
data DebugVariables
```

Show the variables of the stopped frame as a tree; structured values open with right or enter.

---

### `DebugWatch` {#debugwatch}

<small>`commands/commands.zirr:371`</small>

```zirric
data DebugWatch {
	expression: String
}
```

Watch an expression: it is evaluated at every stop, in the chosen frame, and shown in the [watches] pane. Without one, evaluate the watches again.

#### Fields

| Field        | Description |
| ------------ | ----------- |
| `expression` |             |

---

### `Decrement` {#decrement}

<small>`commands/commands.zirr:814`</small>

```zirric
data Decrement
```

Decrement item under cursor

---

### `Delete` {#delete}

<small>`commands/commands.zirr:96`</small>

```zirric
data Delete
```

Delete the buffer's file and close the buffer.

---

### `DeleteCharBackward` {#deletecharbackward}

<small>`commands/commands.zirr:818`</small>

```zirric
data DeleteCharBackward
```

Delete previous char

---

### `DeleteCharForward` {#deletecharforward}

<small>`commands/commands.zirr:822`</small>

```zirric
data DeleteCharForward
```

Delete next char

---

### `DeleteForce` {#deleteforce}

<small>`commands/commands.zirr:100`</small>

```zirric
data DeleteForce
```

Delete the file even with unsaved changes.

---

### `DeleteSelection` {#deleteselection}

<small>`commands/commands.zirr:826`</small>

```zirric
data DeleteSelection
```

Delete selection

---

### `DeleteSelectionNoyank` {#deleteselectionnoyank}

<small>`commands/commands.zirr:830`</small>

```zirric
data DeleteSelectionNoyank
```

Delete selection without yanking

---

### `DeleteWordBackward` {#deletewordbackward}

<small>`commands/commands.zirr:834`</small>

```zirric
data DeleteWordBackward
```

Delete previous word

---

### `DeleteWordForward` {#deletewordforward}

<small>`commands/commands.zirr:838`</small>

```zirric
data DeleteWordForward
```

Delete next word

---

### `DiagnosticsPicker` {#diagnosticspicker}

<small>`commands/commands.zirr:842`</small>

```zirric
data DiagnosticsPicker
```

Open diagnostic picker

---

### `Earlier` {#earlier}

<small>`commands/commands.zirr:241`</small>

```zirric
data Earlier {
	when: String
}
```

Go back n steps in the order the changes were made, across undo branches, or to the text as it was a time period ago, as 5m, 1h30m or 2d.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `when` |             |

---

### `Echo` {#echo}

<small>`commands/commands.zirr:704`</small>

```zirric
data Echo {
	text: String
}
```

Show text in the status line.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `text` |             |

---

### `Encoding` {#encoding}

<small>`commands/commands.zirr:265`</small>

```zirric
data Encoding {
	name: String
}
```

Show or change the encoding the buffer's file is saved in: utf-8, utf-8-bom, latin1, utf-16le, utf-16be or an older one, as windows-1252 or shift_jis.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `EnsureSelectionsForward` {#ensureselectionsforward}

<small>`commands/commands.zirr:846`</small>

```zirric
data EnsureSelectionsForward
```

Ensure all selections face forward

---

### `EqualizeViews` {#equalizeviews}

<small>`commands/commands.zirr:850`</small>

```zirric
data EqualizeViews
```

Make all windows the same size

---

### `ExpandSelection` {#expandselection}

<small>`commands/commands.zirr:854`</small>

```zirric
data ExpandSelection
```

Expand selection to parent syntax node

---

### `ExtendLineAbove` {#extendlineabove}

<small>`commands/commands.zirr:858`</small>

```zirric
data ExtendLineAbove
```

Select current line, if already selected, extend to previous line

---

### `ExtendLineBelow` {#extendlinebelow}

<small>`commands/commands.zirr:862`</small>

```zirric
data ExtendLineBelow
```

Select current line, if already selected, extend to next line

---

### `ExtendSearchNext` {#extendsearchnext}

<small>`commands/commands.zirr:866`</small>

```zirric
data ExtendSearchNext
```

Add next search match to selection

---

### `ExtendSearchPrev` {#extendsearchprev}

<small>`commands/commands.zirr:870`</small>

```zirric
data ExtendSearchPrev
```

Add previous search match to selection

---

### `ExtendToLineBounds` {#extendtolinebounds}

<small>`commands/commands.zirr:874`</small>

```zirric
data ExtendToLineBounds
```

Extend selection to line bounds

---

### `FileExplorer` {#fileexplorer}

<small>`commands/commands.zirr:878`</small>

```zirric
data FileExplorer
```

Open file explorer in workspace root

---

### `FileExplorerInCurrentBufferDirectory` {#fileexplorerincurrentbufferdirectory}

<small>`commands/commands.zirr:882`</small>

```zirric
data FileExplorerInCurrentBufferDirectory
```

Open file explorer at current buffer's directory

---

### `FilePicker` {#filepicker}

<small>`commands/commands.zirr:886`</small>

```zirric
data FilePicker
```

Open file picker

---

### `FilePickerInCurrentBufferDirectory` {#filepickerincurrentbufferdirectory}

<small>`commands/commands.zirr:890`</small>

```zirric
data FilePickerInCurrentBufferDirectory
```

Open file picker at current buffer's directory

---

### `FileTree` {#filetree}

<small>`commands/commands.zirr:894`</small>

```zirric
data FileTree
```

Show the file tree, focus it, or hide it

---

### `FindNextChar` {#findnextchar}

<small>`commands/commands.zirr:898`</small>

```zirric
data FindNextChar {
	@hang.NextKey() char: String
}
```

Move to next occurrence of char

#### Fields

| Field  | Description |
| ------ | ----------- |
| `char` |             |

---

### `FindPrevChar` {#findprevchar}

<small>`commands/commands.zirr:905`</small>

```zirric
data FindPrevChar {
	@hang.NextKey() char: String
}
```

Move to previous occurrence of char

#### Fields

| Field  | Description |
| ------ | ----------- |
| `char` |             |

---

### `FindTillChar` {#findtillchar}

<small>`commands/commands.zirr:912`</small>

```zirric
data FindTillChar {
	@hang.NextKey() char: String
}
```

Move till next occurrence of char

#### Fields

| Field  | Description |
| ------ | ----------- |
| `char` |             |

---

### `FlipSelections` {#flipselections}

<small>`commands/commands.zirr:919`</small>

```zirric
data FlipSelections
```

Flip selection cursor and anchor

---

### `Format` {#format}

<small>`commands/commands.zirr:576`</small>

```zirric
data Format
```

Format the buffer with its language server.

---

### `FormatSelections` {#formatselections}

<small>`commands/commands.zirr:923`</small>

```zirric
data FormatSelections
```

Format selection

---

### `GetOption` {#getoption}

<small>`commands/commands.zirr:662`</small>

```zirric
data GetOption {
	name: String
}
```

Show an option.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `GlobalSearch` {#globalsearch}

<small>`commands/commands.zirr:927`</small>

```zirric
data GlobalSearch
```

Global search in workspace folder

---

### `Goto` {#goto}

<small>`commands/commands.zirr:234`</small>

```zirric
data Goto {
	@hang.Prompt("go to line") line: String
}
```

Go to a line.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `line` |             |

---

### `GotoColumn` {#gotocolumn}

<small>`commands/commands.zirr:931`</small>

```zirric
data GotoColumn
```

Goto column

---

### `GotoDeclaration` {#gotodeclaration}

<small>`commands/commands.zirr:935`</small>

```zirric
data GotoDeclaration
```

Goto declaration

---

### `GotoDefinition` {#gotodefinition}

<small>`commands/commands.zirr:939`</small>

```zirric
data GotoDefinition
```

Goto definition

---

### `GotoFile` {#gotofile}

<small>`commands/commands.zirr:943`</small>

```zirric
data GotoFile
```

Goto files/URLs in selections

---

### `GotoFileHsplit` {#gotofilehsplit}

<small>`commands/commands.zirr:947`</small>

```zirric
data GotoFileHsplit
```

Goto files in selections (hsplit)

---

### `GotoFileStart` {#gotofilestart}

<small>`commands/commands.zirr:951`</small>

```zirric
data GotoFileStart
```

Goto line number <n> else file start

---

### `GotoFileVsplit` {#gotofilevsplit}

<small>`commands/commands.zirr:955`</small>

```zirric
data GotoFileVsplit
```

Goto files in selections (vsplit)

---

### `GotoFirstChange` {#gotofirstchange}

<small>`commands/commands.zirr:959`</small>

```zirric
data GotoFirstChange
```

Goto first change

---

### `GotoFirstDiag` {#gotofirstdiag}

<small>`commands/commands.zirr:963`</small>

```zirric
data GotoFirstDiag
```

Goto first diagnostic

---

### `GotoFirstNonwhitespace` {#gotofirstnonwhitespace}

<small>`commands/commands.zirr:967`</small>

```zirric
data GotoFirstNonwhitespace
```

Goto first non-blank in line

---

### `GotoImplementation` {#gotoimplementation}

<small>`commands/commands.zirr:971`</small>

```zirric
data GotoImplementation
```

Goto implementation

---

### `GotoLastAccessedFile` {#gotolastaccessedfile}

<small>`commands/commands.zirr:975`</small>

```zirric
data GotoLastAccessedFile
```

Goto last accessed file

---

### `GotoLastChange` {#gotolastchange}

<small>`commands/commands.zirr:979`</small>

```zirric
data GotoLastChange
```

Goto last change

---

### `GotoLastDiag` {#gotolastdiag}

<small>`commands/commands.zirr:983`</small>

```zirric
data GotoLastDiag
```

Goto last diagnostic

---

### `GotoLastLine` {#gotolastline}

<small>`commands/commands.zirr:987`</small>

```zirric
data GotoLastLine
```

Goto last line

---

### `GotoLastModification` {#gotolastmodification}

<small>`commands/commands.zirr:991`</small>

```zirric
data GotoLastModification
```

Goto last modification

---

### `GotoLastModifiedFile` {#gotolastmodifiedfile}

<small>`commands/commands.zirr:995`</small>

```zirric
data GotoLastModifiedFile
```

Goto last modified file

---

### `GotoLine` {#gotoline}

<small>`commands/commands.zirr:999`</small>

```zirric
data GotoLine
```

Goto line

---

### `GotoLineEnd` {#gotolineend}

<small>`commands/commands.zirr:1003`</small>

```zirric
data GotoLineEnd
```

Goto line end

---

### `GotoLineEndNewline` {#gotolineendnewline}

<small>`commands/commands.zirr:1007`</small>

```zirric
data GotoLineEndNewline
```

Goto newline at line end

---

### `GotoLineStart` {#gotolinestart}

<small>`commands/commands.zirr:1011`</small>

```zirric
data GotoLineStart
```

Goto line start

---

### `GotoNextChange` {#gotonextchange}

<small>`commands/commands.zirr:1015`</small>

```zirric
data GotoNextChange
```

Goto next change

---

### `GotoNextClass` {#gotonextclass}

<small>`commands/commands.zirr:1019`</small>

```zirric
data GotoNextClass
```

Goto next type definition

---

### `GotoNextDiag` {#gotonextdiag}

<small>`commands/commands.zirr:1023`</small>

```zirric
data GotoNextDiag
```

Goto next diagnostic

---

### `GotoNextFunction` {#gotonextfunction}

<small>`commands/commands.zirr:1027`</small>

```zirric
data GotoNextFunction
```

Goto next function

---

### `GotoNextParagraph` {#gotonextparagraph}

<small>`commands/commands.zirr:1031`</small>

```zirric
data GotoNextParagraph
```

Goto next paragraph

---

### `GotoNextTest` {#gotonexttest}

<small>`commands/commands.zirr:1035`</small>

```zirric
data GotoNextTest
```

Goto next test

---

### `GotoPrevChange` {#gotoprevchange}

<small>`commands/commands.zirr:1039`</small>

```zirric
data GotoPrevChange
```

Goto previous change

---

### `GotoPrevClass` {#gotoprevclass}

<small>`commands/commands.zirr:1043`</small>

```zirric
data GotoPrevClass
```

Goto previous type definition

---

### `GotoPrevDiag` {#gotoprevdiag}

<small>`commands/commands.zirr:1047`</small>

```zirric
data GotoPrevDiag
```

Goto previous diagnostic

---

### `GotoPrevFunction` {#gotoprevfunction}

<small>`commands/commands.zirr:1051`</small>

```zirric
data GotoPrevFunction
```

Goto previous function

---

### `GotoPrevParagraph` {#gotoprevparagraph}

<small>`commands/commands.zirr:1055`</small>

```zirric
data GotoPrevParagraph
```

Goto previous paragraph

---

### `GotoPrevTest` {#gotoprevtest}

<small>`commands/commands.zirr:1059`</small>

```zirric
data GotoPrevTest
```

Goto previous test

---

### `GotoReference` {#gotoreference}

<small>`commands/commands.zirr:1063`</small>

```zirric
data GotoReference
```

Goto references

---

### `GotoTypeDefinition` {#gototypedefinition}

<small>`commands/commands.zirr:1067`</small>

```zirric
data GotoTypeDefinition
```

Goto type definition

---

### `GotoWindowBottom` {#gotowindowbottom}

<small>`commands/commands.zirr:1071`</small>

```zirric
data GotoWindowBottom
```

Goto window bottom

---

### `GotoWindowCenter` {#gotowindowcenter}

<small>`commands/commands.zirr:1075`</small>

```zirric
data GotoWindowCenter
```

Goto window center

---

### `GotoWindowTop` {#gotowindowtop}

<small>`commands/commands.zirr:1079`</small>

```zirric
data GotoWindowTop
```

Goto window top

---

### `GotoWord` {#gotoword}

<small>`commands/commands.zirr:1083`</small>

```zirric
data GotoWord
```

Jump to a two-character label

---

### `GrowViewHeight` {#growviewheight}

<small>`commands/commands.zirr:1087`</small>

```zirric
data GrowViewHeight
```

Heighten the window by a row

---

### `GrowViewWidth` {#growviewwidth}

<small>`commands/commands.zirr:1091`</small>

```zirric
data GrowViewWidth
```

Widen the window by a column

---

### `HalfPageDown` {#halfpagedown}

<small>`commands/commands.zirr:1095`</small>

```zirric
data HalfPageDown
```

Move half page down

---

### `HalfPageUp` {#halfpageup}

<small>`commands/commands.zirr:1099`</small>

```zirric
data HalfPageUp
```

Move half page up

---

### `HighlightName` {#highlightname}

<small>`commands/commands.zirr:305`</small>

```zirric
data HighlightName
```

Show the highlight class under the cursor, which a theme colors: the language server's or the lexer's.

---

### `Hover` {#hover}

<small>`commands/commands.zirr:1103`</small>

```zirric
data Hover
```

Show docs for item under cursor

---

### `Hsplit` {#hsplit}

<small>`commands/commands.zirr:160`</small>

```zirric
data Hsplit {
	path: String
}
```

Split the window one above the other, with a file if given.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `HsplitNew` {#hsplitnew}

<small>`commands/commands.zirr:170`</small>

```zirric
data HsplitNew
```

A scratch buffer in a split below.

---

### `IncomingCalls` {#incomingcalls}

<small>`commands/commands.zirr:619`</small>

```zirric
data IncomingCalls
```

Pick a caller of the function under the cursor.

---

### `Increment` {#increment}

<small>`commands/commands.zirr:1107`</small>

```zirric
data Increment
```

Increment item under cursor

---

### `Indent` {#indent}

<small>`commands/commands.zirr:1111`</small>

```zirric
data Indent
```

Indent selection

---

### `IndentStyle` {#indentstyle}

<small>`commands/commands.zirr:259`</small>

```zirric
data IndentStyle {
	style: String
}
```

Show or change the buffer's indentation.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `style` |             |

---

### `InlayHints` {#inlayhints}

<small>`commands/commands.zirr:613`</small>

```zirric
data InlayHints {
	state: String
}
```

Turn inlay hints on, off, or around.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `state` |             |

---

### `InsertAtLineEnd` {#insertatlineend}

<small>`commands/commands.zirr:1115`</small>

```zirric
data InsertAtLineEnd
```

Insert at end of line

---

### `InsertAtLineStart` {#insertatlinestart}

<small>`commands/commands.zirr:1119`</small>

```zirric
data InsertAtLineStart
```

Insert at start of line

---

### `InsertCompletion` {#insertcompletion}

<small>`commands/commands.zirr:1123`</small>

```zirric
data InsertCompletion
```

Insert before selection and invoke completion popup

---

### `InsertMode` {#insertmode}

<small>`commands/commands.zirr:1127`</small>

```zirric
data InsertMode
```

Insert before selection

---

### `InsertNewline` {#insertnewline}

<small>`commands/commands.zirr:1131`</small>

```zirric
data InsertNewline
```

Insert newline char

---

### `InsertOutput` {#insertoutput}

<small>`commands/commands.zirr:427`</small>

```zirric
data InsertOutput {
	command: String
}
```

Insert what a shell command prints before the selections.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `InsertRegister` {#insertregister}

<small>`commands/commands.zirr:1135`</small>

```zirric
data InsertRegister {
	@hang.NextKey() register: String
}
```

Insert register

#### Fields

| Field      | Description |
| ---------- | ----------- |
| `register` |             |

---

### `InsertTab` {#inserttab}

<small>`commands/commands.zirr:1142`</small>

```zirric
data InsertTab
```

Insert tab char

---

### `JoinSelections` {#joinselections}

<small>`commands/commands.zirr:1146`</small>

```zirric
data JoinSelections
```

Join lines inside selection

---

### `JoinSelectionsSpace` {#joinselectionsspace}

<small>`commands/commands.zirr:1150`</small>

```zirric
data JoinSelectionsSpace
```

Join lines inside selection and select spaces

---

### `JumpBackward` {#jumpbackward}

<small>`commands/commands.zirr:1154`</small>

```zirric
data JumpBackward
```

Jump backward on jumplist

---

### `JumpForward` {#jumpforward}

<small>`commands/commands.zirr:1158`</small>

```zirric
data JumpForward
```

Jump forward on jumplist

---

### `JumpViewDown` {#jumpviewdown}

<small>`commands/commands.zirr:1162`</small>

```zirric
data JumpViewDown
```

Jump to split below

---

### `JumpViewLeft` {#jumpviewleft}

<small>`commands/commands.zirr:1166`</small>

```zirric
data JumpViewLeft
```

Jump to left split

---

### `JumpViewRight` {#jumpviewright}

<small>`commands/commands.zirr:1170`</small>

```zirric
data JumpViewRight
```

Jump to right split

---

### `JumpViewUp` {#jumpviewup}

<small>`commands/commands.zirr:1174`</small>

```zirric
data JumpViewUp
```

Jump to split above

---

### `JumplistClear` {#jumplistclear}

<small>`commands/commands.zirr:309`</small>

```zirric
data JumplistClear
```

Forget the focused window's jumps.

---

### `JumplistPicker` {#jumplistpicker}

<small>`commands/commands.zirr:1178`</small>

```zirric
data JumplistPicker
```

Open jumplist picker

---

### `KeepPrimarySelection` {#keepprimaryselection}

<small>`commands/commands.zirr:1182`</small>

```zirric
data KeepPrimarySelection
```

Keep primary selection

---

### `KeepSelections` {#keepselections}

<small>`commands/commands.zirr:1186`</small>

```zirric
data KeepSelections
```

Keep selections matching regex

---

### `KillToLineEnd` {#killtolineend}

<small>`commands/commands.zirr:1190`</small>

```zirric
data KillToLineEnd
```

Delete till end of line

---

### `KillToLineStart` {#killtolinestart}

<small>`commands/commands.zirr:1194`</small>

```zirric
data KillToLineStart
```

Delete till start of line

---

### `LastPicker` {#lastpicker}

<small>`commands/commands.zirr:1198`</small>

```zirric
data LastPicker
```

Open last picker

---

### `Later` {#later}

<small>`commands/commands.zirr:247`</small>

```zirric
data Later {
	when: String
}
```

Go forward n steps in the order the changes were made, or a time period, as 5m.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `when` |             |

---

### `LeaveMode` {#leavemode}

<small>`commands/commands.zirr:1202`</small>

```zirric
data LeaveMode
```

Leave a plugin's mode

---

### `LineEnding` {#lineending}

<small>`commands/commands.zirr:253`</small>

```zirric
data LineEnding {
	ending: String
}
```

Show or change the buffer's line ending; cr is the classic Mac one.

#### Fields

| Field    | Description |
| -------- | ----------- |
| `ending` |             |

---

### `LogOpen` {#logopen}

<small>`commands/commands.zirr:588`</small>

```zirric
data LogOpen
```

Show the status line's messages so far, errors marked, in a read-only buffer.

---

### `LspInfo` {#lspinfo}

<small>`commands/commands.zirr:580`</small>

```zirric
data LspInfo
```

Show the buffer's servers and what they can do.

---

### `LspLog` {#lsplog}

<small>`commands/commands.zirr:592`</small>

```zirric
data LspLog
```

Show what the buffer's servers logged, and their errors, in a read-only buffer.

---

### `LspMoniker` {#lspmoniker}

<small>`commands/commands.zirr:631`</small>

```zirric
data LspMoniker
```

Show the monikers of the symbol under the cursor: its names across projects, as "scheme:identifier".

---

### `LspRestart` {#lsprestart}

<small>`commands/commands.zirr:603`</small>

```zirric
data LspRestart
```

Restart the buffer's servers.

---

### `LspStop` {#lspstop}

<small>`commands/commands.zirr:607`</small>

```zirric
data LspStop {
	name: String
}
```

Stop the buffer's servers, or one of them.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `LspWorkspaceCommand` {#lspworkspacecommand}

<small>`commands/commands.zirr:596`</small>

```zirric
data LspWorkspaceCommand {
	name: String
	arguments: String
}
```

Pick a command the buffer's servers offer for the whole workspace, or run one by name, with JSON arguments (%{buffer_uri} is the file's URI).

#### Fields

| Field       | Description |
| ----------- | ----------- |
| `name`      |             |
| `arguments` |             |

---

### `MatchBrackets` {#matchbrackets}

<small>`commands/commands.zirr:1206`</small>

```zirric
data MatchBrackets
```

Goto matching bracket

---

### `MergeConsecutiveSelections` {#mergeconsecutiveselections}

<small>`commands/commands.zirr:1210`</small>

```zirric
data MergeConsecutiveSelections
```

Merge consecutive selections

---

### `MergeSelections` {#mergeselections}

<small>`commands/commands.zirr:1214`</small>

```zirric
data MergeSelections
```

Merge selections

---

### `Move` {#move}

<small>`commands/commands.zirr:89`</small>

```zirric
data Move {
	@hang.Prompt("move to") path: String
}
```

Rename the buffer's file; language servers update what refers to it.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `MoveCharLeft` {#movecharleft}

<small>`commands/commands.zirr:1218`</small>

```zirric
data MoveCharLeft
```

Move left

---

### `MoveCharRight` {#movecharright}

<small>`commands/commands.zirr:1222`</small>

```zirric
data MoveCharRight
```

Move right

---

### `MoveLineDown` {#movelinedown}

<small>`commands/commands.zirr:1226`</small>

```zirric
data MoveLineDown
```

Move down

---

### `MoveLineUp` {#movelineup}

<small>`commands/commands.zirr:1230`</small>

```zirric
data MoveLineUp
```

Move up

---

### `MoveNextLongWordEnd` {#movenextlongwordend}

<small>`commands/commands.zirr:1234`</small>

```zirric
data MoveNextLongWordEnd
```

Move to end of next WORD

---

### `MoveNextLongWordStart` {#movenextlongwordstart}

<small>`commands/commands.zirr:1238`</small>

```zirric
data MoveNextLongWordStart
```

Move to start of next WORD

---

### `MoveNextWordEnd` {#movenextwordend}

<small>`commands/commands.zirr:1242`</small>

```zirric
data MoveNextWordEnd
```

Move to end of next word

---

### `MoveNextWordStart` {#movenextwordstart}

<small>`commands/commands.zirr:1246`</small>

```zirric
data MoveNextWordStart
```

Move to start of next word

---

### `MovePrevLongWordStart` {#moveprevlongwordstart}

<small>`commands/commands.zirr:1250`</small>

```zirric
data MovePrevLongWordStart
```

Move to start of previous WORD

---

### `MovePrevWordStart` {#moveprevwordstart}

<small>`commands/commands.zirr:1254`</small>

```zirric
data MovePrevWordStart
```

Move to start of previous word

---

### `MoveVisualLineDown` {#movevisuallinedown}

<small>`commands/commands.zirr:1258`</small>

```zirric
data MoveVisualLineDown
```

Move down

---

### `MoveVisualLineUp` {#movevisuallineup}

<small>`commands/commands.zirr:1262`</small>

```zirric
data MoveVisualLineUp
```

Move up

---

### `New` {#new}

<small>`commands/commands.zirr:150`</small>

```zirric
data New
```

Open a scratch buffer.

---

### `Noop` {#noop}

<small>`commands/commands.zirr:714`</small>

```zirric
data Noop
```

Do nothing.

---

### `NormalMode` {#normalmode}

<small>`commands/commands.zirr:1266`</small>

```zirric
data NormalMode
```

Enter normal mode

---

### `Open` {#open}

<small>`commands/commands.zirr:68`</small>

```zirric
data Open {
	path: String
}
```

Open a file (a folder opens the file picker on it).

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `OpenAbove` {#openabove}

<small>`commands/commands.zirr:1270`</small>

```zirric
data OpenAbove
```

Open new line above selection

---

### `OpenAllFolds` {#openallfolds}

<small>`commands/commands.zirr:1274`</small>

```zirric
data OpenAllFolds
```

Unfold every fold

---

### `OpenBelow` {#openbelow}

<small>`commands/commands.zirr:1278`</small>

```zirric
data OpenBelow
```

Open new line below selection

---

### `OutgoingCalls` {#outgoingcalls}

<small>`commands/commands.zirr:623`</small>

```zirric
data OutgoingCalls
```

Pick a function the one under the cursor calls.

---

### `PageCursorDown` {#pagecursordown}

<small>`commands/commands.zirr:1282`</small>

```zirric
data PageCursorDown
```

Move page and cursor down

---

### `PageCursorHalfDown` {#pagecursorhalfdown}

<small>`commands/commands.zirr:1286`</small>

```zirric
data PageCursorHalfDown
```

Move page and cursor half down

---

### `PageCursorHalfUp` {#pagecursorhalfup}

<small>`commands/commands.zirr:1290`</small>

```zirric
data PageCursorHalfUp
```

Move page and cursor half up

---

### `PageCursorUp` {#pagecursorup}

<small>`commands/commands.zirr:1294`</small>

```zirric
data PageCursorUp
```

Move page and cursor up

---

### `PageDown` {#pagedown}

<small>`commands/commands.zirr:1298`</small>

```zirric
data PageDown
```

Move page down

---

### `PageUp` {#pageup}

<small>`commands/commands.zirr:1302`</small>

```zirric
data PageUp
```

Move page up

---

### `PasteAfter` {#pasteafter}

<small>`commands/commands.zirr:1306`</small>

```zirric
data PasteAfter
```

Paste after selection

---

### `PasteBefore` {#pastebefore}

<small>`commands/commands.zirr:1310`</small>

```zirric
data PasteBefore
```

Paste before selection

---

### `Pipe` {#pipe}

<small>`commands/commands.zirr:415`</small>

```zirric
data Pipe {
	command: String
}
```

Replace the selections with what a shell command makes of them.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `PipeTo` {#pipeto}

<small>`commands/commands.zirr:421`</small>

```zirric
data PipeTo {
	command: String
}
```

Feed the selections to a shell command, ignoring what it prints.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `PrimaryClipboardPasteAfter` {#primaryclipboardpasteafter}

<small>`commands/commands.zirr:554`</small>

```zirric
data PrimaryClipboardPasteAfter
```

Paste the primary selection clipboard after the selections.

---

### `PrimaryClipboardPasteBefore` {#primaryclipboardpastebefore}

<small>`commands/commands.zirr:558`</small>

```zirric
data PrimaryClipboardPasteBefore
```

Paste the primary selection clipboard before the selections.

---

### `PrimaryClipboardPasteReplace` {#primaryclipboardpastereplace}

<small>`commands/commands.zirr:562`</small>

```zirric
data PrimaryClipboardPasteReplace
```

Replace the selections with the primary selection clipboard.

---

### `PrimaryClipboardYank` {#primaryclipboardyank}

<small>`commands/commands.zirr:544`</small>

```zirric
data PrimaryClipboardYank
```

Yank the primary selection to the primary selection clipboard.

---

### `PrimaryClipboardYankJoin` {#primaryclipboardyankjoin}

<small>`commands/commands.zirr:548`</small>

```zirric
data PrimaryClipboardYankJoin {
	separator: String
}
```

Yank the selections, joined, to the primary selection clipboard.

#### Fields

| Field       | Description |
| ----------- | ----------- |
| `separator` |             |

---

### `Prompt` {#prompt}

<small>`commands/commands.zirr:698`</small>

```zirric
data Prompt {
	text: String
}
```

Open the command line with text typed, as prompt terminal, for the rest to be typed: what a key binds for a command that needs arguments.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `text` |             |

---

### `Quit` {#quit}

<small>`commands/commands.zirr:122`</small>

```zirric
data Quit
```

Close the window; quit with the last one.

---

### `QuitAll` {#quitall}

<small>`commands/commands.zirr:130`</small>

```zirric
data QuitAll
```

Quit.

---

### `QuitAllForce` {#quitallforce}

<small>`commands/commands.zirr:134`</small>

```zirric
data QuitAllForce
```

Quit, dropping unsaved changes.

---

### `QuitForce` {#quitforce}

<small>`commands/commands.zirr:126`</small>

```zirric
data QuitForce
```

Close the window, dropping unsaved changes.

---

### `Read` {#read}

<small>`commands/commands.zirr:74`</small>

```zirric
data Read {
	@hang.Prompt("insert file") path: String
}
```

Insert a file's contents at the selections.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `RecentFilePicker` {#recentfilepicker}

<small>`commands/commands.zirr:1314`</small>

```zirric
data RecentFilePicker
```

Open recently used file picker

---

### `RecordMacro` {#recordmacro}

<small>`commands/commands.zirr:1318`</small>

```zirric
data RecordMacro
```

Record macro

---

### `Recover` {#recover}

<small>`commands/commands.zirr:104`</small>

```zirric
data Recover
```

Take back the unsaved changes kept from a crash.

---

### `RecoverDiscard` {#recoverdiscard}

<small>`commands/commands.zirr:108`</small>

```zirric
data RecoverDiscard
```

Drop the unsaved changes kept from a crash.

---

### `Redo` {#redo}

<small>`commands/commands.zirr:1322`</small>

```zirric
data Redo
```

Redo change

---

### `Redraw` {#redraw}

<small>`commands/commands.zirr:710`</small>

```zirric
data Redraw
```

Draw the screen again.

---

### `Reflow` {#reflow}

<small>`commands/commands.zirr:228`</small>

```zirric
data Reflow {
	width: String
}
```

Rewrap the selections at the text width.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `width` |             |

---

### `Reload` {#reload}

<small>`commands/commands.zirr:81`</small>

```zirric
data Reload
```

Read the buffer's file again, dropping unsaved changes.

---

### `ReloadAll` {#reloadall}

<small>`commands/commands.zirr:85`</small>

```zirric
data ReloadAll
```

Read every buffer's file again.

---

### `RemovePrimarySelection` {#removeprimaryselection}

<small>`commands/commands.zirr:1326`</small>

```zirric
data RemovePrimarySelection
```

Remove primary selection

---

### `RemoveSelections` {#removeselections}

<small>`commands/commands.zirr:1330`</small>

```zirric
data RemoveSelections
```

Remove selections matching regex

---

### `RenameSymbol` {#renamesymbol}

<small>`commands/commands.zirr:1334`</small>

```zirric
data RenameSymbol
```

Rename symbol

---

### `ReopenEncoding` {#reopenencoding}

<small>`commands/commands.zirr:271`</small>

```zirric
data ReopenEncoding {
	name: String
}
```

Read the buffer's file again in another encoding, for a file that opened garbled; :reload keeps it.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `RepeatLastInsert` {#repeatlastinsert}

<small>`commands/commands.zirr:1338`</small>

```zirric
data RepeatLastInsert
```

Repeat last insert

---

### `RepeatLastMotion` {#repeatlastmotion}

<small>`commands/commands.zirr:1342`</small>

```zirric
data RepeatLastMotion
```

Repeat last motion

---

### `Replace` {#replace}

<small>`commands/commands.zirr:206`</small>

```zirric
data Replace {
	@hang.Prompt("replace") regex: String
	@hang.Prompt("with") text: String
}
```

Replace matches in the selections, or the buffer when they are cursors, choosing them in a picker.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `regex` |             |
| `text`  |             |

---

### `ReplaceAll` {#replaceall}

<small>`commands/commands.zirr:215`</small>

```zirric
data ReplaceAll {
	@hang.Prompt("replace everywhere") regex: String
	@hang.Prompt("with") text: String
}
```

Replace matches in every workspace file, choosing them in a picker.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `regex` |             |
| `text`  |             |

---

### `ReplaceChar` {#replacechar}

<small>`commands/commands.zirr:1346`</small>

```zirric
data ReplaceChar {
	@hang.NextKey() char: String
}
```

Replace with new char

#### Fields

| Field  | Description |
| ------ | ----------- |
| `char` |             |

---

### `ReplaceWithYanked` {#replacewithyanked}

<small>`commands/commands.zirr:1353`</small>

```zirric
data ReplaceWithYanked
```

Replace with yanked text

---

### `ReplayMacro` {#replaymacro}

<small>`commands/commands.zirr:1357`</small>

```zirric
data ReplayMacro
```

Replay macro

---

### `ResetDiffChange` {#resetdiffchange}

<small>`commands/commands.zirr:277`</small>

```zirric
data ResetDiffChange
```

Undo the unstaged changes in the selections' hunks.

---

### `RotateSelectionContentsBackward` {#rotateselectioncontentsbackward}

<small>`commands/commands.zirr:1361`</small>

```zirric
data RotateSelectionContentsBackward
```

Rotate selections contents backward

---

### `RotateSelectionContentsForward` {#rotateselectioncontentsforward}

<small>`commands/commands.zirr:1365`</small>

```zirric
data RotateSelectionContentsForward
```

Rotate selection contents forward

---

### `RotateSelectionsBackward` {#rotateselectionsbackward}

<small>`commands/commands.zirr:1369`</small>

```zirric
data RotateSelectionsBackward
```

Rotate selections backward

---

### `RotateSelectionsForward` {#rotateselectionsforward}

<small>`commands/commands.zirr:1373`</small>

```zirric
data RotateSelectionsForward
```

Rotate selections forward

---

### `RotateView` {#rotateview}

<small>`commands/commands.zirr:1377`</small>

```zirric
data RotateView
```

Goto next window

---

### `Rsearch` {#rsearch}

<small>`commands/commands.zirr:1381`</small>

```zirric
data Rsearch
```

Reverse search for regex pattern

---

### `Run` {#run}

<small>`commands/commands.zirr:445`</small>

```zirric
data Run {
	command: String
}
```

Run a shell command in the background, its output streaming into a window below; again with no command.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `RunEof` {#runeof}

<small>`commands/commands.zirr:506`</small>

```zirric
data RunEof
```

Close the running command's input, as ctrl+d in a terminal.

---

### `RunInput` {#runinput}

<small>`commands/commands.zirr:500`</small>

```zirric
data RunInput {
	text: String
}
```

Send a line to the running command, or without text the selections.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `text` |             |

---

### `RunShellCommand` {#runshellcommand}

<small>`commands/commands.zirr:439`</small>

```zirric
data RunShellCommand {
	command: String
}
```

Run a shell command and show what it prints.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `RunStop` {#runstop}

<small>`commands/commands.zirr:451`</small>

```zirric
data RunStop
```

Stop the command :run started, and what it started.

---

### `RustRunnables` {#rustrunnables}

<small>`commands/commands.zirr:651`</small>

```zirric
data RustRunnables
```

Pick what rust-analyzer can run at the cursor (tests, binaries) and run it with :run.

---

### `SaveSelection` {#saveselection}

<small>`commands/commands.zirr:1385`</small>

```zirric
data SaveSelection
```

Save current selection to jumplist

---

### `ScrollDown` {#scrolldown}

<small>`commands/commands.zirr:1389`</small>

```zirric
data ScrollDown
```

Scroll view down

---

### `ScrollUp` {#scrollup}

<small>`commands/commands.zirr:1393`</small>

```zirric
data ScrollUp
```

Scroll view up

---

### `Search` {#search}

<small>`commands/commands.zirr:1397`</small>

```zirric
data Search
```

Search for regex pattern

---

### `SearchNext` {#searchnext}

<small>`commands/commands.zirr:1401`</small>

```zirric
data SearchNext
```

Select next search match

---

### `SearchPrev` {#searchprev}

<small>`commands/commands.zirr:1405`</small>

```zirric
data SearchPrev
```

Select previous search match

---

### `SearchSelection` {#searchselection}

<small>`commands/commands.zirr:1409`</small>

```zirric
data SearchSelection
```

Use current selection as search pattern

---

### `SearchSelectionDetectWordBoundaries` {#searchselectiondetectwordboundaries}

<small>`commands/commands.zirr:1413`</small>

```zirric
data SearchSelectionDetectWordBoundaries
```

Use current selection as the search pattern, automatically wrapping with `\b` on word boundaries

---

### `SelectAll` {#selectall}

<small>`commands/commands.zirr:1417`</small>

```zirric
data SelectAll
```

Select whole document

---

### `SelectMode` {#selectmode}

<small>`commands/commands.zirr:1421`</small>

```zirric
data SelectMode
```

Enter selection extend mode

---

### `SelectNextSibling` {#selectnextsibling}

<small>`commands/commands.zirr:1425`</small>

```zirric
data SelectNextSibling
```

Select next sibling in the syntax tree

---

### `SelectPrevSibling` {#selectprevsibling}

<small>`commands/commands.zirr:1429`</small>

```zirric
data SelectPrevSibling
```

Select previous sibling in the syntax tree

---

### `SelectReferencesToSymbolUnderCursor` {#selectreferencestosymbolundercursor}

<small>`commands/commands.zirr:1433`</small>

```zirric
data SelectReferencesToSymbolUnderCursor
```

Select symbol references

---

### `SelectRegex` {#selectregex}

<small>`commands/commands.zirr:1437`</small>

```zirric
data SelectRegex
```

Select all regex matches inside selections

---

### `SelectTextobjectAround` {#selecttextobjectaround}

<small>`commands/commands.zirr:1441`</small>

```zirric
data SelectTextobjectAround {
	@hang.NextKey() object: String
}
```

Select around object

#### Fields

| Field    | Description |
| -------- | ----------- |
| `object` |             |

---

### `SelectTextobjectInner` {#selecttextobjectinner}

<small>`commands/commands.zirr:1448`</small>

```zirric
data SelectTextobjectInner {
	@hang.NextKey() object: String
}
```

Select inside object

#### Fields

| Field    | Description |
| -------- | ----------- |
| `object` |             |

---

### `SessionRestore` {#sessionrestore}

<small>`commands/commands.zirr:313`</small>

```zirric
data SessionRestore
```

Reopen the files open when hang last quit in this directory, as hang --restore does.

---

### `SetLanguage` {#setlanguage}

<small>`commands/commands.zirr:680`</small>

```zirric
data SetLanguage {
	name: String
}
```

Highlight the buffer as another language.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `SetOption` {#setoption}

<small>`commands/commands.zirr:655`</small>

```zirric
data SetOption {
	name: String
	value: String
}
```

Change an option.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `name`  |             |
| `value` |             |

---

### `ShellAppendOutput` {#shellappendoutput}

<small>`commands/commands.zirr:1455`</small>

```zirric
data ShellAppendOutput
```

Append shell command output after selections

---

### `ShellInsertOutput` {#shellinsertoutput}

<small>`commands/commands.zirr:1459`</small>

```zirric
data ShellInsertOutput
```

Insert shell command output before selections

---

### `ShellKeepPipe` {#shellkeeppipe}

<small>`commands/commands.zirr:1463`</small>

```zirric
data ShellKeepPipe
```

Filter selections with shell predicate

---

### `ShellPipe` {#shellpipe}

<small>`commands/commands.zirr:1467`</small>

```zirric
data ShellPipe
```

Pipe selections through shell command

---

### `ShellPipeTo` {#shellpipeto}

<small>`commands/commands.zirr:1471`</small>

```zirric
data ShellPipeTo
```

Pipe selections into shell command ignoring output

---

### `ShowClipboardProvider` {#showclipboardprovider}

<small>`commands/commands.zirr:566`</small>

```zirric
data ShowClipboardProvider
```

Show which program hang uses for the clipboard.

---

### `ShowDirectory` {#showdirectory}

<small>`commands/commands.zirr:118`</small>

```zirric
data ShowDirectory
```

Show the working folder.

---

### `ShrinkSelection` {#shrinkselection}

<small>`commands/commands.zirr:1475`</small>

```zirric
data ShrinkSelection
```

Shrink selection to previously expanded syntax node

---

### `ShrinkToLineBounds` {#shrinktolinebounds}

<small>`commands/commands.zirr:1479`</small>

```zirric
data ShrinkToLineBounds
```

Shrink selection to line bounds

---

### `ShrinkViewHeight` {#shrinkviewheight}

<small>`commands/commands.zirr:1483`</small>

```zirric
data ShrinkViewHeight
```

Lower the window by a row

---

### `ShrinkViewWidth` {#shrinkviewwidth}

<small>`commands/commands.zirr:1487`</small>

```zirric
data ShrinkViewWidth
```

Narrow the window by a column

---

### `SmartTab` {#smarttab}

<small>`commands/commands.zirr:1491`</small>

```zirric
data SmartTab
```

Insert tab if all cursors have all whitespace to their left

---

### `Sort` {#sort}

<small>`commands/commands.zirr:224`</small>

```zirric
data Sort
```

Sort the selections' texts.

---

### `SplitSelection` {#splitselection}

<small>`commands/commands.zirr:1495`</small>

```zirric
data SplitSelection
```

Split selections on regex matches

---

### `SplitSelectionOnNewline` {#splitselectiononnewline}

<small>`commands/commands.zirr:1499`</small>

```zirric
data SplitSelectionOnNewline
```

Split selection on newlines

---

### `StageHunk` {#stagehunk}

<small>`commands/commands.zirr:281`</small>

```zirric
data StageHunk
```

Stage the changes in the selections' hunks, as the buffer has them, with git add.

---

### `Subtypes` {#subtypes}

<small>`commands/commands.zirr:635`</small>

```zirric
data Subtypes
```

Pick a subtype of the type under the cursor.

---

### `Supertypes` {#supertypes}

<small>`commands/commands.zirr:627`</small>

```zirric
data Supertypes
```

Pick a supertype of the type under the cursor.

---

### `SurroundAdd` {#surroundadd}

<small>`commands/commands.zirr:1503`</small>

```zirric
data SurroundAdd {
	@hang.NextKey() char: String
}
```

Surround add

#### Fields

| Field  | Description |
| ------ | ----------- |
| `char` |             |

---

### `SurroundDelete` {#surrounddelete}

<small>`commands/commands.zirr:1510`</small>

```zirric
data SurroundDelete {
	@hang.NextKey() char: String
}
```

Surround delete

#### Fields

| Field  | Description |
| ------ | ----------- |
| `char` |             |

---

### `SurroundReplace` {#surroundreplace}

<small>`commands/commands.zirr:1517`</small>

```zirric
data SurroundReplace {
	@hang.NextKey() from: String
	@hang.NextKey() to: String
}
```

Surround replace

#### Fields

| Field  | Description |
| ------ | ----------- |
| `from` |             |
| `to`   |             |

---

### `Suspend` {#suspend}

<small>`commands/commands.zirr:1526`</small>

```zirric
data Suspend
```

Suspend and return to shell

---

### `SwapViewDown` {#swapviewdown}

<small>`commands/commands.zirr:1530`</small>

```zirric
data SwapViewDown
```

Swap with split below

---

### `SwapViewLeft` {#swapviewleft}

<small>`commands/commands.zirr:1534`</small>

```zirric
data SwapViewLeft
```

Swap with left split

---

### `SwapViewRight` {#swapviewright}

<small>`commands/commands.zirr:1538`</small>

```zirric
data SwapViewRight
```

Swap with right split

---

### `SwapViewUp` {#swapviewup}

<small>`commands/commands.zirr:1542`</small>

```zirric
data SwapViewUp
```

Swap with split above

---

### `SwitchCase` {#switchcase}

<small>`commands/commands.zirr:1546`</small>

```zirric
data SwitchCase
```

Switch (toggle) case

---

### `SwitchToLowercase` {#switchtolowercase}

<small>`commands/commands.zirr:1550`</small>

```zirric
data SwitchToLowercase
```

Switch to lowercase

---

### `SwitchToUppercase` {#switchtouppercase}

<small>`commands/commands.zirr:1554`</small>

```zirric
data SwitchToUppercase
```

Switch to uppercase

---

### `SymbolPicker` {#symbolpicker}

<small>`commands/commands.zirr:1558`</small>

```zirric
data SymbolPicker
```

Open symbol picker

---

### `Terminal` {#terminal}

<small>`commands/commands.zirr:285`</small>

```zirric
data Terminal {
	command: String
}
```

Run the command, or your shell, in a terminal split below; esc gives the keys back to hang, i types again, esc esc sends esc.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `Theme` {#theme}

<small>`commands/commands.zirr:674`</small>

```zirric
data Theme {
	name: String
}
```

Switch the theme.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `TillPrevChar` {#tillprevchar}

<small>`commands/commands.zirr:1562`</small>

```zirric
data TillPrevChar {
	@hang.NextKey() char: String
}
```

Move till previous occurrence of char

#### Fields

| Field  | Description |
| ------ | ----------- |
| `char` |             |

---

### `ToggleBlockComments` {#toggleblockcomments}

<small>`commands/commands.zirr:1569`</small>

```zirric
data ToggleBlockComments
```

Block comment/uncomment selections

---

### `ToggleBreakpoint` {#togglebreakpoint}

<small>`commands/commands.zirr:1573`</small>

```zirric
data ToggleBreakpoint
```

Toggle breakpoint

---

### `ToggleComments` {#togglecomments}

<small>`commands/commands.zirr:1577`</small>

```zirric
data ToggleComments
```

Comment/uncomment selections

---

### `ToggleFold` {#togglefold}

<small>`commands/commands.zirr:1581`</small>

```zirric
data ToggleFold
```

Fold or unfold the block at the cursor

---

### `ToggleLineComments` {#togglelinecomments}

<small>`commands/commands.zirr:1585`</small>

```zirric
data ToggleLineComments
```

Line comment/uncomment selections

---

### `ToggleOption` {#toggleoption}

<small>`commands/commands.zirr:668`</small>

```zirric
data ToggleOption {
	name: String
}
```

Turn an on/off option around.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `TransposeView` {#transposeview}

<small>`commands/commands.zirr:1589`</small>

```zirric
data TransposeView
```

Transpose splits

---

### `TrimSelections` {#trimselections}

<small>`commands/commands.zirr:1593`</small>

```zirric
data TrimSelections
```

Trim whitespace from selections

---

### `Tutor` {#tutor}

<small>`commands/commands.zirr:584`</small>

```zirric
data Tutor
```

Open the tutor: a short course in hang's keys, done in place.

---

### `Undo` {#undo}

<small>`commands/commands.zirr:1597`</small>

```zirric
data Undo
```

Undo change

---

### `Unindent` {#unindent}

<small>`commands/commands.zirr:1601`</small>

```zirric
data Unindent
```

Unindent selection

---

### `UnstageHunk` {#unstagehunk}

<small>`commands/commands.zirr:297`</small>

```zirric
data UnstageHunk
```

Unstage the staged changes in the selections' hunks, keeping them in the file.

---

### `Update` {#update}

<small>`commands/commands.zirr:64`</small>

```zirric
data Update
```

Write the buffer only if it has unsaved changes.

---

### `Vsplit` {#vsplit}

<small>`commands/commands.zirr:154`</small>

```zirric
data Vsplit {
	path: String
}
```

Split the window side by side, with a file if given.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `VsplitNew` {#vsplitnew}

<small>`commands/commands.zirr:166`</small>

```zirric
data VsplitNew
```

A scratch buffer in a side-by-side split.

---

### `Wclose` {#wclose}

<small>`commands/commands.zirr:1605`</small>

```zirric
data Wclose
```

Close window

---

### `Wonly` {#wonly}

<small>`commands/commands.zirr:1609`</small>

```zirric
data Wonly
```

Close windows except current

---

### `WorkspaceDiagnosticsPicker` {#workspacediagnosticspicker}

<small>`commands/commands.zirr:1613`</small>

```zirric
data WorkspaceDiagnosticsPicker
```

Open workspace diagnostic picker

---

### `WorkspaceSymbolPicker` {#workspacesymbolpicker}

<small>`commands/commands.zirr:1617`</small>

```zirric
data WorkspaceSymbolPicker
```

Open workspace symbol picker

---

### `Write` {#write}

<small>`commands/commands.zirr:12`</small>

```zirric
data Write {
	path: String
}
```

Write the buffer, to path if given (the buffer is then named after it).

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `WriteAll` {#writeall}

<small>`commands/commands.zirr:48`</small>

```zirric
data WriteAll
```

Write every modified buffer.

---

### `WriteAllForce` {#writeallforce}

<small>`commands/commands.zirr:52`</small>

```zirric
data WriteAllForce
```

Write every modified buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders.

---

### `WriteBufferClose` {#writebufferclose}

<small>`commands/commands.zirr:24`</small>

```zirric
data WriteBufferClose {
	path: String
}
```

Write the buffer, then close it.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `WriteBufferCloseForce` {#writebuffercloseforce}

<small>`commands/commands.zirr:30`</small>

```zirric
data WriteBufferCloseForce {
	path: String
}
```

Write the buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then close it.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `WriteForce` {#writeforce}

<small>`commands/commands.zirr:18`</small>

```zirric
data WriteForce {
	path: String
}
```

Write, replacing a file changed elsewhere, existing or read-only, and creating missing folders.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `WriteQuit` {#writequit}

<small>`commands/commands.zirr:36`</small>

```zirric
data WriteQuit {
	path: String
}
```

Write the buffer, then close the window.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `WriteQuitAll` {#writequitall}

<small>`commands/commands.zirr:56`</small>

```zirric
data WriteQuitAll
```

Write every modified buffer, then quit.

---

### `WriteQuitAllForce` {#writequitallforce}

<small>`commands/commands.zirr:60`</small>

```zirric
data WriteQuitAllForce
```

Write every modified buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then quit.

---

### `WriteQuitForce` {#writequitforce}

<small>`commands/commands.zirr:42`</small>

```zirric
data WriteQuitForce {
	path: String
}
```

Write, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then close the window, even with other buffers unsaved.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `path` |             |

---

### `Yank` {#yank}

<small>`commands/commands.zirr:1621`</small>

```zirric
data Yank
```

Yank selection

---

### `YankDiagnostic` {#yankdiagnostic}

<small>`commands/commands.zirr:570`</small>

```zirric
data YankDiagnostic {
	register: String
}
```

Yank the diagnostics under the selections, to the clipboard unless a register is given.

#### Fields

| Field      | Description |
| ---------- | ----------- |
| `register` |             |

---

### `YankJoin` {#yankjoin}

<small>`commands/commands.zirr:510`</small>

```zirric
data YankJoin {
	separator: String
}
```

Yank the selections joined into one.

#### Fields

| Field       | Description |
| ----------- | ----------- |
| `separator` |             |

---

### `YankMainSelectionToClipboard` {#yankmainselectiontoclipboard}

<small>`commands/commands.zirr:1625`</small>

```zirric
data YankMainSelectionToClipboard
```

Yank main selection to clipboard
