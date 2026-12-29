package lsp

import (
	"os"
	"testing"
)

// TestServerTableIsCurrent checks the manual lists the built-in servers
// as Defaults has them (go run ./tools/docgen).
func TestServerTableIsCurrent(t *testing.T) {
	page, err := os.ReadFile("../../manual/docs/language-servers.md")
	if err != nil {
		t.Fatal(err)
	}
	want, ok := WithServerTable(string(page))
	if !ok {
		t.Fatal("manual/docs/language-servers.md lacks the server table's marker lines")
	}
	if want != string(page) {
		t.Error("manual/docs/language-servers.md's server table is out of date: run go run ./tools/docgen")
	}
}
