package lsp

import (
	"fmt"
	"sort"
	"strings"
)

// The manual's language server page holds the table of built-in servers
// between these lines; tools/docgen rewrites what is between them.
const (
	TableBegin = "<!-- built-in servers: written by go run ./tools/docgen -->"
	TableEnd   = "<!-- end of built-in servers -->"
)

// ServerTable is the markdown table of the built-in servers.
func ServerTable() string {
	var b strings.Builder
	b.WriteString("| Name | Runs | Files | Root markers | Formats on write |\n|---|---|---|---|---|\n")
	code := func(xs []string) string {
		out := make([]string, len(xs))
		for i, x := range xs {
			out[i] = "`" + x + "`"
		}
		return strings.Join(out, ", ")
	}
	for _, s := range Defaults() {
		var files, except []string
		all := false
		for f := range s.Files {
			switch {
			case f == "*":
				all = true
			case strings.HasPrefix(f, "!"):
				except = append(except, f[1:])
			default:
				files = append(files, f)
			}
		}
		sort.Strings(files)
		sort.Strings(except)
		what := code(files)
		if all {
			what = "every file"
			if len(except) > 0 {
				what += " but " + code(except)
			}
		}
		format := ""
		if s.AutoFormat {
			format = "yes"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s | %s |\n", s.Name, strings.Join(s.Command, " "), what, code(s.RootMarkers), format)
	}
	return b.String()
}

// WithServerTable returns a page with the table between its marker lines
// replaced by the current one, or false when the page lacks the markers.
func WithServerTable(page string) (string, bool) {
	i := strings.Index(page, TableBegin)
	j := strings.Index(page, TableEnd)
	if i < 0 || j < i {
		return page, false
	}
	return page[:i] + TableBegin + "\n\n" + ServerTable() + "\n" + page[j:], true
}
