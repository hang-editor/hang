// Package cmdargs reads and writes the arguments of a command line as
// typed after `:`.
//
// Arguments are separated by spaces. One that starts with a quote ends
// at the matching one: '…' is taken as written, "…" reads \" and \\ as
// a quote and a backslash. Others are taken as written, backslashes
// included, so Windows paths need no quoting. A command's last argument
// is often the rest of the line as written (a shell command, a message):
// Cut gives it.
package cmdargs

import "strings"

// Cut reads up to n arguments from line and gives the rest of the line
// after them, as written but without the spaces around it.
func Cut(line string, n int) (args []string, rest string) {
	rest = strings.TrimLeft(line, " \t")
	for len(args) < n && rest != "" {
		var arg string
		arg, rest = word(rest)
		args = append(args, arg)
		rest = strings.TrimLeft(rest, " \t")
	}
	return args, strings.TrimRight(rest, " \t")
}

// Split reads every argument of line.
func Split(line string) []string {
	args, _ := Cut(line, len(line))
	return args
}

// word reads one argument at the start of s, which has no leading space.
func word(s string) (string, string) {
	switch s[0] {
	case '\'':
		if end := strings.IndexByte(s[1:], '\''); end >= 0 {
			return s[1 : 1+end], s[2+end:]
		}
		return s[1:], ""
	case '"':
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			switch c := s[i]; {
			case c == '"':
				return b.String(), s[i+1:]
			case c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\'):
				i++
				b.WriteByte(s[i])
			default:
				b.WriteByte(c)
			}
		}
		return b.String(), ""
	}
	end := strings.IndexAny(s, " \t")
	if end < 0 {
		return s, ""
	}
	return s[:end], s[end:]
}

// Quote writes s so that Cut reads it back as one argument.
func Quote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t") && s[0] != '"' && s[0] != '\'' {
		return s
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

// Line writes a command line: name and its arguments, every one but the
// last quoted as needed, and the last as written, the rest of the line,
// unless quoteLast. Empty arguments at the end are left out.
func Line(name string, args []string, quoteLast bool) string {
	for len(args) > 0 && args[len(args)-1] == "" {
		args = args[:len(args)-1]
	}
	parts := []string{name}
	for i, a := range args {
		if i < len(args)-1 || quoteLast {
			a = Quote(a)
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}
