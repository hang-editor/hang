package app

import (
	"fmt"
	"sort"
	"strconv"
)

// option is a setting :set, :get, :toggle and the config's options
// change, under Helix's name.
type option struct {
	get func(m *Model) string
	set func(m *Model, v string) error
	// isBool lets :toggle flip it.
	isBool bool
}

func boolOption(p func(*Model) *bool, changed func(*Model)) option {
	return option{
		get: func(m *Model) string { return strconv.FormatBool(*p(m)) },
		set: func(m *Model, v string) error {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("takes true or false")
			}
			*p(m) = b
			if changed != nil {
				changed(m)
			}
			return nil
		},
		isBool: true,
	}
}

func intOption(p func(*Model) *int, lo, hi int) option {
	return option{
		get: func(m *Model) string { return strconv.Itoa(*p(m)) },
		set: func(m *Model, v string) error {
			n, err := strconv.Atoi(v)
			if err != nil || n < lo || n > hi {
				return fmt.Errorf("takes a number from %d to %d", lo, hi)
			}
			*p(m) = n
			return nil
		},
	}
}

// options are the settings hang has.
var options = map[string]option{
	"soft-wrap.enable": boolOption(func(m *Model) *bool { return &m.softWrap }, nil),
	"cursor-blink":     boolOption(func(m *Model) *bool { return &m.cursorBlink }, nil),
	"mouse":            boolOption(func(m *Model) *bool { return &m.mouseOn }, nil),
	"inline-blame":     boolOption(func(m *Model) *bool { return &m.inlineBlame }, nil),
	"lsp.display-inlay-hints": boolOption(func(m *Model) *bool { return &m.inlayHints }, func(m *Model) {
		for _, b := range m.bufs {
			b.hintsAsked = -1
		}
	}),
	"scrolloff":  intOption(func(m *Model) *int { return &m.scrolloff }, 0, 1000),
	"text-width": intOption(func(m *Model) *int { return &m.textWidth }, 1, 10000),
	"indent-style": {
		// The shown buffer's: a config has none to set it for.
		get: func(m *Model) string { return indentStyleName(m.b.ed.Indent()) },
		set: func(m *Model, v string) error {
			if m.b == nil {
				return fmt.Errorf("is a buffer's: set it with :indent-style")
			}
			return m.setIndentStyle(v)
		},
	},
}

// OptionNames lists the options, sorted.
func OptionNames() []string {
	names := make([]string, 0, len(options))
	for n := range options {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// setOption sets an option by name.
func (m *Model) setOption(name, value string) error {
	o, ok := options[name]
	if !ok {
		return fmt.Errorf("unknown option %s", name)
	}
	if err := o.set(m, value); err != nil {
		return fmt.Errorf("%s %w", name, err)
	}
	return nil
}
