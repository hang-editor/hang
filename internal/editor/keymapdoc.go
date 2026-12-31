package editor

import (
	"fmt"
	"strings"

	"github.com/hang-editor/hang/internal/keys"
)

// KeymapDoc writes the keys of modes as a docmd page: a table per mode,
// then one per submap (the space menu, g, ctrl+w…), each key with its
// command's name and help. The docs' keys page is generated with it
// (go run ./tools/docgen), so it shows what hang binds.
func KeymapDoc(modes []*Mode) string {
	var b strings.Builder
	b.WriteString(`---
title: "Keys"
description: "Every key hang binds by default, mode by mode and menu by menu."
---

<!-- Generated from hang's keymaps by go run ./tools/docgen. Do not edit. -->

# Keys

These are hang's default keys, generated from its keymaps. A key that
opens a menu (a submap) leads to its own table below; press it and wait
to see the menu in hang too. Counts go before a key (` + "`3w`" + `), or after a menu's
key (` + "`g 10 g`" + ` goes to line 10, as ` + "`10 g g`" + ` does), and
` + "`\"`" + ` and a register name before a key that yanks, pastes or records.
[Key bindings](/bindings) shows how to change them.
`)
	documented := map[*keys.Keymap]string{} // submaps already listed, by where
	for _, mode := range modes {
		fmt.Fprintf(&b, "\n## %s mode\n\n", titleCase(mode.Name))
		switch {
		case mode.Insert:
			b.WriteString("Keys that are not bound here type themselves.\n\n")
		}
		if p := mode.Keys.Parent; p != nil {
			fmt.Fprintf(&b, "Every key of %s mode works here too, except for these:\n\n", p.Name)
		}
		var subs []submapAt
		writeKeyTable(&b, "", mode.Keys, &subs)
		for len(subs) > 0 {
			s := subs[0]
			subs = subs[1:]
			fmt.Fprintf(&b, "\n### %s %s\n\n", titleCase(mode.Name), code(s.prefix))
			if where, ok := documented[s.k]; ok {
				fmt.Fprintf(&b, "The same as %s.\n", where)
				continue
			}
			documented[s.k] = fmt.Sprintf("%s in %s mode", code(s.prefix), mode.Name)
			if s.k.Sticky {
				b.WriteString("This menu stays open after a key, until `esc` or a key it does not have.\n\n")
			}
			writeKeyTable(&b, s.prefix+" ", s.k, &subs)
		}
	}
	bound, seen := map[string]bool{}, map[*keys.Keymap]bool{}
	for _, mode := range modes {
		collectBound(mode.Keys, bound, seen)
	}
	b.WriteString("\n## Commands without a key\n\n" +
		"These run as `:` commands, or from a key of your own ([Key bindings](/bindings)).\n\n" +
		"| Command | What it does |\n|---|---|\n")
	for _, name := range CommandNames() {
		if !bound[name] {
			_, help := commandDoc(commandsByName[name])
			fmt.Fprintf(&b, "| %s | %s |\n", code(":"+name), cell(help))
		}
	}
	return b.String()
}

// collectBound marks the names of the commands k and its submaps bind,
// its parents' included, each keymap once.
func collectBound(k *keys.Keymap, bound map[string]bool, seen map[*keys.Keymap]bool) {
	for ; k != nil && !seen[k]; k = k.Parent {
		seen[k] = true
		for _, e := range k.Entries() {
			if e.Binding.Submap != nil {
				collectBound(e.Binding.Submap, bound, seen)
				continue
			}
			name, _ := commandDoc(e.Binding.Command)
			bound[name] = true
		}
	}
}

type submapAt struct {
	prefix string
	k      *keys.Keymap
}

// writeKeyTable lists a keymap's own keys; submaps are queued for their
// own tables.
func writeKeyTable(b *strings.Builder, prefix string, k *keys.Keymap, subs *[]submapAt) {
	b.WriteString("| Key | Command | What it does |\n|---|---|---|\n")
	for _, e := range k.Entries() {
		seq := prefix + e.Key
		if e.Binding.Submap != nil {
			fmt.Fprintf(b, "| %s | menu | see %s below |\n", code(seq), code(seq))
			*subs = append(*subs, submapAt{seq, e.Binding.Submap})
			continue
		}
		name, help := commandDoc(e.Binding.Command)
		fmt.Fprintf(b, "| %s | %s | %s |\n", code(seq), code(":"+name), cell(help))
	}
}

// commandDoc is a bound command's name and help.
func commandDoc(c keys.Command) (string, string) {
	switch c := c.(type) {
	case *Motion:
		return c.Name, c.Help
	case *Action:
		return c.Name, c.Help
	}
	return fmt.Sprintf("%T", c), ""
}

// code writes s as inline code that survives a Markdown table: backticks
// get a longer fence, pipes are escaped.
func code(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

// cell escapes a table cell's text.
func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
