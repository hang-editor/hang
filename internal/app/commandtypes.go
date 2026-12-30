package app

import (
	"fmt"
	"strings"
	"sync"

	"github.com/hang-editor/hang/internal/editor"
)

// argFields names the fields of a command's type from the arguments
// its docs give, where the words themselves do not make good names.
var argFields = map[string][]string{
	"[n|period]":         {"when"},
	"[tabs or 1-8]":      {"style"},
	"[setting [value]]":  {"setting", "value"},
	"[name [arguments]]": {"name", "arguments"},
	"[on or off]":        {"state"},
	"[lf, crlf or cr]":   {"ending"},
	"[filter…|all|none]": {"filters"},
	"<name>":             {"name"},
}

// commandType is a command as hang.commands declares it.
type commandType struct {
	name, typeName, help string
	fields               []string
}

// commandTypes lists every command, the typable ones under their main
// names first, then those only keys run, each with its type's name and
// its arguments as fields.
func commandTypes() []commandType {
	var out []commandType
	for _, g := range commandDocs {
		for _, c := range g.commands {
			out = append(out, commandType{name: c.names[0], help: c.help, fields: fieldsOf(c.args)})
		}
	}
	for _, name := range editor.CommandNames() {
		if _, typed := typableCommands[name]; typed {
			continue
		}
		c, _ := editor.CommandByName(name)
		help := ""
		switch c := c.(type) {
		case *editor.Motion:
			help = c.Help
		case *editor.Action:
			help = c.Help
		}
		out = append(out, commandType{name: name, help: help})
	}
	for i := range out {
		out[i].typeName = typeNameOf(out[i].name)
	}
	return out
}

// fieldsOf names the fields of a command taking args, as "[path]" or
// "regex text".
func fieldsOf(args string) []string {
	if f, ok := argFields[args]; ok {
		return f
	}
	var out []string
	for _, w := range strings.Fields(args) {
		out = append(out, strings.Trim(w, "[]<>"))
	}
	return out
}

// typeNameOf is a command's type's name: "write-all!" is WriteAllForce.
func typeNameOf(name string) string {
	force := strings.HasSuffix(name, "!")
	var b strings.Builder
	for _, w := range strings.Split(strings.TrimSuffix(name, "!"), "-") {
		if w != "" {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	if force {
		b.WriteString("Force")
	}
	return b.String()
}

// CommandTypes is commands/commands.zirr, the module hang.commands,
// which declares every built-in command as a data type marked with
// @hang.Command.
func CommandTypes() string {
	var b strings.Builder
	b.WriteString("mod hang.commands\n\n// Every built-in command, as a type marked with @hang.Command. Written by\n// go run ./tools/docgen from hang's command tables; do not edit.\n\nimport hang\n")
	for _, c := range commandTypes() {
		help := strings.TrimSpace(c.help)
		b.WriteString("\n")
		if help != "" {
			fmt.Fprintf(&b, "// %s\n", strings.ReplaceAll(help, "\n", "\n// "))
		}
		fmt.Fprintf(&b, "@hang.Command(%q)\ndata %s {", c.name, c.typeName)
		if len(c.fields) == 0 {
			b.WriteString("}\n")
			continue
		}
		b.WriteString("\n")
		for _, f := range c.fields {
			fmt.Fprintf(&b, "\t%s: String\n", f)
		}
		b.WriteString("}\n")
	}
	return b.String()
}

// commandFields are the fields of every typable command, under each of
// its names.
var commandFields = sync.OnceValue(func() map[string][]string {
	out := map[string][]string{}
	for _, g := range commandDocs {
		for _, c := range g.commands {
			for _, n := range c.names {
				out[n] = fieldsOf(c.args)
			}
		}
	}
	return out
})
