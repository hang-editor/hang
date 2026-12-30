package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// option is a setting :set, :get, :toggle and the config's options
// change, under Helix's name.
type option struct {
	get func(m *Model) string
	set func(m *Model, v string) error
	// isBool lets :toggle flip it.
	isBool bool
	// values are what it takes, for completion, when they are few.
	values []string
}

// choiceOption is an option taking one of a few words.
func choiceOption(p func(*Model) *string, values ...string) option {
	return option{
		get: func(m *Model) string { return *p(m) },
		set: func(m *Model, v string) error {
			for _, w := range values {
				if v == w {
					*p(m) = v
					return nil
				}
			}
			return fmt.Errorf("takes %s", strings.Join(values, " or "))
		},
		values: values,
	}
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
	"mcp":              boolOption(func(m *Model) *bool { return &m.mcpOn }, nil),
	"agent": {
		get: func(m *Model) string { return m.agentName },
		set: func(m *Model, v string) error {
			if v == "" {
				m.agentName = ""
				return nil
			}
			var names []string
			for _, a := range m.opts.Agents {
				if a.Name == v {
					m.agentName = v
					return nil
				}
				names = append(names, a.Name)
			}
			return fmt.Errorf("takes an agent hang knows: %s, or nothing for the first one installed", strings.Join(names, ", "))
		},
	},
	"inline-blame":         boolOption(func(m *Model) *bool { return &m.inlineBlame }, nil),
	"debug.inline-values":  boolOption(func(m *Model) *bool { return &m.inlineValues }, nil),
	"line-number":          choiceOption(func(m *Model) *string { return &m.lineNumber }, "absolute", "relative"),
	"indent-guides.render": boolOption(func(m *Model) *bool { return &m.indentGuides }, nil),
	"whitespace.render":    choiceOption(func(m *Model) *string { return &m.whitespace }, "none", "all"),
	"bufferline":           choiceOption(func(m *Model) *string { return &m.bufferline }, "never", "always", "multiple"),
	"statusline.left":      statusOption(func(m *Model) *[]string { return &m.statusLeft }),
	"statusline.center":    statusOption(func(m *Model) *[]string { return &m.statusCenter }),
	"statusline.right":     statusOption(func(m *Model) *[]string { return &m.statusRight }),
	"cursorline":           boolOption(func(m *Model) *bool { return &m.cursorLine }, nil),
	"auto-pairs":           boolOption(func(m *Model) *bool { return &m.shared.AutoPairs }, nil),
	"lsp.display-inlay-hints": boolOption(func(m *Model) *bool { return &m.inlayHints }, func(m *Model) {
		for _, b := range m.bufs {
			b.hintsAsked = -1
		}
	}),
	"scrolloff":   intOption(func(m *Model) *int { return &m.scrolloff }, 0, 1000),
	"text-width":  intOption(func(m *Model) *int { return &m.textWidth }, 1, 10000),
	"key-timeout": intOption(func(m *Model) *int { return &m.keyTimeout }, 0, 60000),
	"rulers": {
		get: func(m *Model) string {
			s := make([]string, len(m.rulers))
			for i, r := range m.rulers {
				s[i] = strconv.Itoa(r)
			}
			return strings.Join(s, ",")
		},
		set: func(m *Model, v string) error {
			var rulers []int
			for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
				n, err := strconv.Atoi(f)
				if err != nil || n < 1 || n > 10000 {
					return fmt.Errorf("takes columns from 1 to 10000, as 80,120, or nothing")
				}
				rulers = append(rulers, n)
			}
			m.rulers = rulers
			return nil
		},
	},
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
		return fmt.Errorf("unknown option %s%s", name, didYouMean(name, OptionNames()))
	}
	if err := o.set(m, value); err != nil {
		return fmt.Errorf("%s %w", name, err)
	}
	return nil
}

// rulerColumns are the screen columns of win's text that show a ruler:
// the rulers option's and the file's .editorconfig max_line_length, moved
// by the horizontal scroll. last is one past the rightmost.
func (m *Model) rulerColumns(win *window, left int) (cols map[int]bool, last int) {
	rulers := m.rulers
	if n, ok := win.b.config.Int("max_line_length"); ok && n > 0 {
		rulers = append(rulers[:len(rulers):len(rulers)], n)
	}
	for _, r := range rulers {
		if c := r - 1 - left; c >= 0 {
			if cols == nil {
				cols = map[int]bool{}
			}
			cols[c] = true
			last = max(last, c+1)
		}
	}
	return cols, last
}
