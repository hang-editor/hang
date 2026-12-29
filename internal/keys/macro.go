package keys

import (
	"fmt"
	"strings"
)

// FormatMacro writes keys the way macros are stored in registers: a
// one-character key as itself, any other key in angle brackets, as in
// "wd<esc><alt+s>".
func FormatMacro(keys []string) string {
	var b strings.Builder
	for _, k := range keys {
		if len([]rune(k)) == 1 && k != "<" {
			b.WriteString(k)
		} else {
			b.WriteString("<" + k + ">")
		}
	}
	return b.String()
}

// helixNames are Helix's names for keys inside angle brackets, so macros
// written for Helix replay too.
var helixNames = map[string]string{"ret": "enter", "lt": "<", "gt": ">", "minus": "-", "del": "delete", "pageup": "pgup", "pagedown": "pgdown"}

// ParseMacro reads keys written by FormatMacro, or in Helix's notation
// ("<C-w>", "<A-s>", "<ret>").
func ParseMacro(s string) ([]string, error) {
	var keys []string
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '<' {
			keys = append(keys, string(rs[i]))
			continue
		}
		end := i + 1
		for end < len(rs) && rs[end] != '>' {
			end++
		}
		if end == len(rs) {
			return nil, fmt.Errorf("unclosed < at %d", i)
		}
		name := string(rs[i+1 : end])
		if name == "" {
			return nil, fmt.Errorf("empty <> at %d", i)
		}
		keys = append(keys, normalizeHelixKey(name))
		i = end
	}
	return keys, nil
}

func normalizeHelixKey(name string) string {
	var mods []string
	for {
		switch {
		case strings.HasPrefix(name, "C-"):
			mods = append(mods, "ctrl")
		case strings.HasPrefix(name, "A-"):
			mods = append(mods, "alt")
		case strings.HasPrefix(name, "S-"):
			mods = append(mods, "shift")
		default:
			if n, ok := helixNames[name]; ok {
				name = n
			}
			if len(mods) == 0 {
				return name
			}
			return strings.Join(mods, "+") + "+" + name
		}
		name = name[2:]
	}
}
