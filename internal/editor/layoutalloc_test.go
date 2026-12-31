package editor

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/hang-editor/hang/internal/text"
)

// Laying out a long line up to a position far into it allocates its
// glyphs once, not in arrays doubling through the line.
func TestPartLayoutAllocatesOnce(t *testing.T) {
	tx := text.NewRope(strings.Repeat("var a=function(b){return b+1};", 1_000_000/31) + "\n")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	l := LayoutLinePart(tx, 0, 118, 4, nil, -1, tx.Len()-2)
	runtime.ReadMemStats(&after)
	glyphs := uint64(len(l.Glyphs)) * uint64(unsafe.Sizeof(Glyph{}))
	if got := after.TotalAlloc - before.TotalAlloc; got > 3*glyphs {
		t.Errorf("laying out %d glyphs (%d MB) allocated %d MB", len(l.Glyphs), glyphs>>20, got>>20)
	}
}
