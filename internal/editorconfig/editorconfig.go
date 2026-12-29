// Package editorconfig reads .editorconfig files (editorconfig.org): the
// properties of a file come from every .editorconfig in its folder and the
// folders above, up to one with root = true; nearer files and later
// sections win.
package editorconfig

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Properties maps lower-case property names to their values. Values of the
// standard properties are lower-case too.
type Properties map[string]string

// Bool returns a true/false property, and whether it is set.
func (p Properties) Bool(name string) (value, ok bool) {
	switch p[name] {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// Int returns a numeric property, and whether it is set.
func (p Properties) Int(name string) (int, bool) {
	n, err := strconv.Atoi(p[name])
	return n, err == nil && n > 0
}

// IndentUnit returns the indent unit the properties ask for, or "" when
// they say nothing. detected is the unit guessed from the text, used for
// the width of space indentation when no width is given.
func (p Properties) IndentUnit(detected string) string {
	switch p["indent_style"] {
	case "tab":
		return "\t"
	case "space":
		n, ok := p.Int("indent_size")
		if !ok && p["indent_size"] == "tab" {
			n, ok = p.Int("tab_width")
		}
		if !ok {
			if strings.Trim(detected, " ") == "" && detected != "" {
				return detected
			}
			n = 4
		}
		return strings.Repeat(" ", n)
	}
	return ""
}

// standard lists the properties whose values are case-insensitive.
var standard = map[string]bool{
	"indent_style": true, "indent_size": true, "tab_width": true, "end_of_line": true,
	"charset": true, "trim_trailing_whitespace": true, "insert_final_newline": true, "root": true,
}

// For returns the properties of the file at path.
func For(path string) (Properties, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Collect the files from the root down, so nearer ones apply last.
	var files []*file
	for dir := filepath.Dir(abs); ; {
		f, err := parseFile(filepath.Join(dir, ".editorconfig"))
		if err != nil {
			return nil, err
		}
		if f != nil {
			f.dir = dir
			files = append([]*file{f}, files...)
			if f.root {
				break
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	props := Properties{}
	for _, f := range files {
		rel, err := filepath.Rel(f.dir, abs)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		for _, s := range f.sections {
			if s.match(rel) {
				for _, kv := range s.props {
					props[kv[0]] = kv[1]
				}
			}
		}
	}
	for k, v := range props {
		if v == "unset" {
			delete(props, k)
		}
	}
	// Defaults the specification derives.
	if props["indent_style"] == "tab" && props["indent_size"] == "" {
		props["indent_size"] = "tab"
	}
	if props["indent_size"] == "tab" && props["tab_width"] != "" {
		// indent_size follows tab_width; IndentUnit reads it from there.
	} else if _, ok := props.Int("indent_size"); ok && props["tab_width"] == "" {
		props["tab_width"] = props["indent_size"]
	}
	return props, nil
}

type file struct {
	dir      string
	root     bool
	sections []section
}

type section struct {
	re     *regexp.Regexp
	ranges [][2]int // numeric ranges, one per capture group
	props  [][2]string
}

func (s section) match(rel string) bool {
	if s.re == nil {
		return false
	}
	m := s.re.FindStringSubmatch(rel)
	if m == nil {
		return false
	}
	for i, r := range s.ranges {
		n, err := strconv.Atoi(m[i+1])
		if err != nil || n < r[0] || n > r[1] {
			return false
		}
	}
	return true
}

// parseFile reads one .editorconfig; a missing file is nil.
func parseFile(path string) (*file, error) {
	fh, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	f := &file{}
	var cur *section
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || line[0] == '#' || line[0] == ';':
		case line[0] == '[' && strings.HasSuffix(line, "]"):
			re, ranges := compileGlob(line[1 : len(line)-1])
			f.sections = append(f.sections, section{re: re, ranges: ranges})
			cur = &f.sections[len(f.sections)-1]
		default:
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
			if standard[k] {
				v = strings.ToLower(v)
			}
			if cur == nil {
				if k == "root" {
					f.root = v == "true"
				}
				continue
			}
			cur.props = append(cur.props, [2]string{k, v})
		}
	}
	return f, sc.Err()
}

var numRange = regexp.MustCompile(`^\{([+-]?\d+)\.\.([+-]?\d+)\}`)

// compileGlob turns an EditorConfig glob into a regular expression over
// slash-separated paths relative to the .editorconfig's folder. A glob
// without a slash matches file names in any folder.
func compileGlob(glob string) (*regexp.Regexp, [][2]int) {
	var b strings.Builder
	var ranges [][2]int
	hasSlash := strings.Contains(glob, "/")
	glob = strings.TrimPrefix(glob, "/")
	depth := 0 // open braces
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch c {
		case '\\':
			if i+1 < len(glob) {
				i++
				b.WriteString(regexp.QuoteMeta(string(glob[i])))
			}
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				b.WriteString(".*")
				i++
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '[':
			end := strings.IndexByte(glob[i+1:], ']')
			if end < 0 || strings.Contains(glob[i+1:i+1+end], "/") {
				b.WriteString(`\[`)
				continue
			}
			class := glob[i+1 : i+1+end]
			b.WriteByte('[')
			if strings.HasPrefix(class, "!") || strings.HasPrefix(class, "^") {
				b.WriteByte('^')
				class = class[1:]
			}
			b.WriteString(strings.ReplaceAll(class, `\`, `\\`))
			b.WriteByte(']')
			i += end + 1
		case '{':
			if m := numRange.FindStringSubmatch(glob[i:]); m != nil {
				lo, _ := strconv.Atoi(m[1])
				hi, _ := strconv.Atoi(m[2])
				ranges = append(ranges, [2]int{min(lo, hi), max(lo, hi)})
				b.WriteString(`([+-]?\d+)`)
				i += len(m[0]) - 1
				continue
			}
			// A brace without a comma before its close is literal.
			if close := matchingBrace(glob, i); close < 0 || !strings.Contains(glob[i:close], ",") {
				b.WriteString(`\{`)
				continue
			}
			depth++
			b.WriteString("(?:")
		case ',':
			if depth > 0 {
				b.WriteByte('|')
			} else {
				b.WriteByte(',')
			}
		case '}':
			if depth > 0 {
				depth--
				b.WriteByte(')')
			} else {
				b.WriteString(`\}`)
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	prefix := "^"
	if !hasSlash {
		prefix = "^(?:.*/)?"
	}
	re, err := regexp.Compile(prefix + b.String() + "$")
	if err != nil {
		return nil, nil
	}
	return re, ranges
}

// matchingBrace returns the index of the brace closing the one at open, or
// -1.
func matchingBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
