package app

import (
	"os"
	"sort"
	"testing"
)

// Every name a typable command answers to is documented once, and the
// docs' commands page is current (go run ./tools/docgen).
func TestCommandDocs(t *testing.T) {
	documented := map[string]bool{}
	for _, g := range commandDocs {
		for _, c := range g.commands {
			for _, n := range c.names {
				if documented[n] {
					t.Errorf(":%s is documented twice", n)
				}
				documented[n] = true
			}
		}
	}
	var missing, unknown []string
	for n := range typableCommands {
		if !documented[n] {
			missing = append(missing, n)
		}
	}
	for n := range commandAliases {
		if !documented[n] {
			missing = append(missing, n)
		}
	}
	for n := range documented {
		_, typable := typableCommands[n]
		_, alias := commandAliases[n]
		if !typable && !alias {
			unknown = append(unknown, n)
		}
	}
	sort.Strings(missing)
	sort.Strings(unknown)
	if len(missing) > 0 {
		t.Errorf("not documented: %v", missing)
	}
	if len(unknown) > 0 {
		t.Errorf("documented but unknown: %v", unknown)
	}
	got, err := os.ReadFile("../../docs/pages/commands.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != CommandsDoc() {
		t.Error("docs/pages/commands.md is out of date: run go run ./tools/docgen")
	}
}
