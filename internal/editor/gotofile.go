package editor

import (
	"strings"
	"unicode"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// FileTarget is something to open: the path or URL under a cursor or a
// selection's text, with the cursor it came from.
type FileTarget struct {
	Text   string
	Cursor int
}

// OpenFiles asks the program to open targets, as Helix's goto_file.
// Split is "", "hsplit" or "vsplit": each file opens in a new split.
type OpenFiles struct {
	Targets []FileTarget
	Split   string
}

// GotoFile opens the file (or URL) each selection names: a one-character
// selection names the path around it, a longer one its own text.
var GotoFile = &Action{Name: "goto_file", Help: "Goto files/URLs in selections", Run: func(e *Editor, c Ctx) { e.gotoFile("") }}

// GotoFileHSplit and GotoFileVSplit open them in splits.
var (
	GotoFileHSplit = &Action{Name: "goto_file_hsplit", Help: "Goto files in selections (hsplit)", Run: func(e *Editor, c Ctx) { e.gotoFile("hsplit") }}
	GotoFileVSplit = &Action{Name: "goto_file_vsplit", Help: "Goto files in selections (vsplit)", Run: func(e *Editor, c Ctx) { e.gotoFile("vsplit") }}
)

func (e *Editor) gotoFile(split string) {
	t := e.text
	var targets []FileTarget
	for _, r := range e.sel.Ranges {
		cur := r.Cursor(t)
		var s string
		if from, to := r.From(), r.To(); to <= text.NextGraphemeBoundary(t, from) {
			s = pathAround(t.Slice(t.LineStart(t.ByteToLine(cur)), t.LineEnd(t.ByteToLine(cur))), cur-t.LineStart(t.ByteToLine(cur)))
		} else {
			s = strings.TrimSpace(t.Slice(from, to))
		}
		if s != "" {
			targets = append(targets, FileTarget{Text: s, Cursor: cur})
		}
	}
	if len(targets) == 0 {
		e.Fail("no file under the cursor")
		return
	}
	e.Emit(OpenFiles{Targets: targets, Split: split})
}

// pathAround returns the path-like word of line around byte offset at,
// without punctuation that ends a sentence.
func pathAround(line string, at int) string {
	if at < 0 || at >= len(line) || !isPathChar(rune(line[at])) && line[at] < 0x80 {
		return ""
	}
	from, to := at, at
	for from > 0 {
		r := rune(line[from-1])
		if r < 0x80 && !isPathChar(r) {
			break
		}
		from--
	}
	for to < len(line) {
		r := rune(line[to])
		if r < 0x80 && !isPathChar(r) {
			break
		}
		to++
	}
	return strings.TrimRight(line[from:to], ".,:;!?")
}

func isPathChar(r rune) bool {
	return !unicode.IsSpace(r) && !strings.ContainsRune("\"'`<>()[]{}|,;", r)
}
