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

// keyFields names the fields of commands that wait for keys, where
// "char" is no good name.
var keyFields = map[string][]string{
	"surround-replace":         {"from", "to"},
	"insert-register":          {"register"},
	"select-textobject-inner":  {"object"},
	"select-textobject-around": {"object"},
}

// editorFields are the fields of a command keys run: the keys it waits
// for, which hang asks for when they are not given.
func editorFields(name string, c any) []string {
	n := editor.Takes(c)
	if n == 0 {
		return nil
	}
	if f, ok := keyFields[name]; ok {
		return f
	}
	return []string{"char"}
}

// promptLabels are the typed commands whose arguments hang asks for in
// the status line when they are not given, the label of each.
var promptLabels = map[string][]string{
	"replace":     {"replace", "with"},
	"replace-all": {"replace everywhere", "with"},
	"goto":        {"go to line"},
	"read":        {"insert file"},
	"move":        {"move to"},
}

// commandType is a command as hang.commands declares it.
type commandType struct {
	name, typeName, help string
	fields               []string
	// fills are the attributes hang fills each field by, "" for none.
	fills []string
}

// commandTypes lists every command, the typable ones under their main
// names first, then those only keys run, each with its type's name and
// its arguments as fields.
func commandTypes() []commandType {
	var out []commandType
	for _, g := range commandDocs {
		for _, c := range g.commands {
			ct := commandType{name: c.names[0], help: c.help, fields: fieldsOf(c.args)}
			if labels, ok := promptLabels[ct.name]; ok {
				for _, l := range labels {
					ct.fills = append(ct.fills, fmt.Sprintf("@hang.Prompt(%q)", l))
				}
			}
			out = append(out, ct)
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
		ct := commandType{name: name, help: help, fields: editorFields(name, c)}
		for range ct.fields {
			ct.fills = append(ct.fills, "@hang.NextKey()")
		}
		out = append(out, ct)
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
	b.WriteString(`// Every built-in command of the hang editor, as a type to bind keys to.
//
// A type is named after its command (` + "`buffer-next`" + ` is ` + "`BufferNext`" + `, ` + "`:write!`" + ` is ` + "`WriteForce`" + `) and carries ` + "`@hang.Command`" + ` with the command's name. Its fields are the command's arguments, all strings; ` + "`\"\"`" + ` leaves an optional one out. [Key bindings](/bindings) shows how to bind them, and [Commands](/commands) and [Keys](/keys) say what each one does.
mod hang.commands

// Written by go run ./tools/docgen from hang's command tables; do not edit.

import hang
`)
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
		for i, f := range c.fields {
			if i < len(c.fills) && c.fills[i] != "" {
				fmt.Fprintf(&b, "\t%s\n", c.fills[i])
			}
			fmt.Fprintf(&b, "\t%s: String\n", f)
		}
		b.WriteString("}\n")
	}
	return b.String()
}

// commandFields are the fields of every command, under each of its
// names.
var commandFields = sync.OnceValue(func() map[string][]string {
	out := map[string][]string{}
	for _, name := range editor.CommandNames() {
		c, _ := editor.CommandByName(name)
		if f := editorFields(name, c); f != nil {
			out[name] = f
		}
	}
	for _, g := range commandDocs {
		for _, c := range g.commands {
			for _, n := range c.names {
				out[n] = fieldsOf(c.args)
			}
		}
	}
	return out
})

// mainName is the main name of a typed command known by name.
func mainName(name string) string {
	if canonical, ok := commandAliases[name]; ok {
		name = canonical
	}
	return mainNames()[name]
}

var mainNames = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, g := range commandDocs {
		for _, c := range g.commands {
			for _, n := range c.names {
				out[n] = c.names[0]
			}
		}
	}
	return out
})
