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

func TestFoldServerRanges(t *testing.T) {
	// A brace block: the server's range keeps the closing brace shown.
	e := New("func a() {\n\tif x {\n\t\ty()\n\t}\n}\nrest\n", HelixModes(), "normal")
	e.SetFoldRanges([][2]int{{0, 3}, {1, 2}})
	e.HandleKeys("z a")
	if last, ok := e.FoldAfter(0); !ok || last != 3 {
		t.Errorf("on the header: fold to %d %v", last, ok)
	}
	e.HandleKeys("z R j j z a") // inside the inner range: the inner one folds
	if last, ok := e.FoldAfter(1); !ok || last != 2 || cursorLine(e) != 1 {
		t.Errorf("inside: fold to %d %v, cursor %d", last, ok, cursorLine(e))
	}
	// The ranges move with edits.
	e.HandleKeys("z R g g O n e w esc j z a")
	if last, ok := e.FoldAfter(1); !ok || last != 4 {
		t.Errorf("after an edit: fold to %d %v", last, ok)
	}
	// Where no range applies, indentation decides.
	e = New("plain\n\tdeep\nfunc\n", HelixModes(), "normal")
	e.SetFoldRanges([][2]int{})
	e.HandleKeys("z a")
	if _, ok := e.FoldAfter(0); !ok {
		t.Errorf("no indentation fallback")
	}
}

func TestCloseAllFolds(t *testing.T) {
	e := New("a\n\tb\n\t\tc\n\td\ne\nf\n\tg\n", HelixModes(), "normal")
	e.HandleKeys("2 g g z M") // the cursor is on b, inside the first block
	if l, ok := e.FoldAfter(0); !ok || l != 3 {
		t.Errorf("first block: %d %v", l, ok)
	}
	if l, ok := e.FoldAfter(5); !ok || l != 6 {
		t.Errorf("second block: %d %v", l, ok)
	}
	if len(e.Folds()) != 2 || cursorLine(e) != 0 {
		t.Errorf("folds %v, cursor on %d", e.Folds(), cursorLine(e))
	}
	// With server ranges, only theirs.
	e = New("x {\ny\n}\nz {\nw\n}\n", HelixModes(), "normal")
	e.SetFoldRanges([][2]int{{0, 1}, {3, 4}})
	e.HandleKeys("z M")
	if len(e.Folds()) != 2 || !e.Hidden(1) || !e.Hidden(4) || e.Hidden(2) {
		t.Errorf("server folds %v", e.Folds())
	}
}
