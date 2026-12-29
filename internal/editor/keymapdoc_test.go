package editor

import (
	"os"
	"strings"
	"testing"
)

// The manual's keys page is what KeymapDoc makes of the default keymaps:
// after changing a binding, run go run ./tools/docgen.
func TestKeymapDocIsCurrent(t *testing.T) {
	want := KeymapDoc(HelixModes())
	got, err := os.ReadFile("../../manual/docs/keys.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Error("manual/docs/keys.md is out of date: run go run ./tools/docgen")
	}
	for _, s := range []string{"## Normal mode", "### Normal `space`", "| `space f` | `file_picker` |", "## Insert mode", "Every key of normal mode works here too"} {
		if !strings.Contains(want, s) {
			t.Errorf("the page lacks %q", s)
		}
	}
}
