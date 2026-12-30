package app

import (
	"os"
	"testing"
)

// commands.zirr is written from the command tables, and every command
// gets a type of its own.
func TestCommandTypes(t *testing.T) {
	got, err := os.ReadFile("../../commands.zirr")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != CommandTypes() {
		t.Error("commands.zirr is out of date: run go run ./tools/docgen")
	}
	seen := map[string]string{}
	for _, c := range commandTypes() {
		if other, ok := seen[c.typeName]; ok {
			t.Errorf("%s and %s are both hang.%s", other, c.name, c.typeName)
		}
		seen[c.typeName] = c.name
		if !isCommand(c.name) {
			t.Errorf("%s is not a command : takes", c.name)
		}
	}
}
