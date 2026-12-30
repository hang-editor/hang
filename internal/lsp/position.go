package lsp

import (
	"unicode/utf16"
	"unicode/utf8"

	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/text"
)

// Position converts a byte offset into a position in the encoding the
// server chose.
func Position(t text.Rope, off int, enc lsp.PositionEncodingKind) lsp.Position {
	off = max(0, min(off, t.Len()))
	line := t.ByteToLine(off)
	prefix := t.Slice(t.LineStart(line), off)
	col := len(prefix)
	if enc != lsp.UTF8 {
		col = 0
		for _, r := range prefix { // invalid bytes come as U+FFFD: one unit
			col += max(utf16.RuneLen(r), 1)
		}
	}
	return lsp.Position{Line: uint32(line), Character: uint32(col)}
}

// Offset converts a position into a byte offset. Positions past a line's
// end or the text's end are clamped, as the specification asks.
func Offset(t text.Rope, p lsp.Position, enc lsp.PositionEncodingKind) int {
	line := int(p.Line)
	if line >= t.LenLines() {
		return t.Len()
	}
	start, end := t.LineStart(line), t.LineEnd(line)
	want := int(p.Character)
	if enc == lsp.UTF8 {
		// A column inside a character, from a server that counts
		// wrongly, goes to the character's start.
		line := t.Slice(start, end)
		at := min(want, len(line))
		for at > 0 && at < len(line) && !utf8.RuneStart(line[at]) {
			at--
		}
		return start + at
	}
	units := 0
	for i, r := range t.Slice(start, end) {
		if units >= want {
			return start + i
		}
		units += max(utf16.RuneLen(r), 1)
	}
	return end
}

// Range converts byte offsets into a range.
func Range(t text.Rope, from, to int, enc lsp.PositionEncodingKind) lsp.Range {
	return lsp.Range{Start: Position(t, from, enc), End: Position(t, to, enc)}
}

// ContentChanges turns changes to old into didChange events, which the
// server applies one after the other: the last edit goes first, so the
// positions of the others, computed on old, stay true.
func ContentChanges(old text.Rope, c text.ChangeSet, enc lsp.PositionEncodingKind) []lsp.TextDocumentContentChangeEvent {
	edits := c.Edits()
	out := make([]lsp.TextDocumentContentChangeEvent, 0, len(edits))
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		r := Range(old, e.From, e.To, enc)
		out = append(out, lsp.TextDocumentContentChangeEvent{Range: &r, Text: e.Text})
	}
	return out
}
