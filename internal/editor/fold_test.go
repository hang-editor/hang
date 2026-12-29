package editor

import (
	"strings"
	"testing"
)

const foldDoc = "func a\n\tone\n\ttwo\n\nfunc b\n\tthree\nend\n"

func cursorLine(e *Editor) int {
	t := e.Text()
	return t.ByteToLine(e.Selection().PrimaryRange().Cursor(t))
}

func TestFoldByIndent(t *testing.T) {
	e := New(foldDoc, HelixModes(), "normal")
	e.HandleKeys("j z a") // from inside the block: the header folds
	if got := cursorLine(e); got != 0 {
		t.Fatalf("cursor on line %d, want the header", got)
	}
	if last, ok := e.FoldAfter(0); !ok || last != 2 {
		t.Fatalf("fold after line 0: %d %v", last, ok)
	}
	if !e.Hidden(1) || !e.Hidden(2) || e.Hidden(3) {
		t.Errorf("hidden: %v %v %v", e.Hidden(1), e.Hidden(2), e.Hidden(3))
	}
	// j steps over the fold; k back onto its header.
	e.HandleKeys("j")
	if got := cursorLine(e); got != 3 {
		t.Errorf("j went to line %d", got)
	}
	e.HandleKeys("k")
	if got := cursorLine(e); got != 0 {
		t.Errorf("k went to line %d", got)
	}
	e.HandleKeys("2 j")
	if got := cursorLine(e); got != 4 {
		t.Errorf("2 j went to line %d", got)
	}
	// An edit above moves the fold.
	e.HandleKeys("g g O x x esc")
	if last, ok := e.FoldAfter(1); !ok || last != 3 {
		t.Errorf("after an edit above, fold after line 1: %d %v", last, ok)
	}
	// Searching into the fold opens it.
	e.HandleKeys("/ t w o enter")
	if e.Hidden(3) || len(e.Folds()) != 0 {
		t.Errorf("search did not open the fold: %v", e.Folds())
	}
	// z a on a header toggles; z R opens everything.
	e.HandleKeys("g g j z a")
	if len(e.Folds()) != 1 {
		t.Fatalf("folds: %v", e.Folds())
	}
	e.HandleKeys("z a")
	if len(e.Folds()) != 0 {
		t.Errorf("z a on the header did not unfold")
	}
	e.HandleKeys("z a g e z a z R")
	if len(e.Folds()) != 0 {
		t.Errorf("z R left %v", e.Folds())
	}
	if !strings.HasPrefix(e.Text().String(), "xx\n") {
		t.Errorf("text: %q", e.Text().String())
	}
}

func TestFoldNothingToFold(t *testing.T) {
	e := New("a\nb\n", HelixModes(), "normal")
	e.HandleKeys("z a")
	if len(e.Folds()) != 0 || e.Message == "" {
		t.Errorf("folds %v, message %q", e.Folds(), e.Message)
	}
}
