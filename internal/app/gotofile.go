package app

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

type lspFileTargets struct {
	b       *buffer
	targets []string
	split   string
}

// gotoFiles opens what g f found under the cursors. A document link of the
// language server at a cursor wins over the text there.
func (m *Model) gotoFiles(targets []editor.FileTarget, split string) tea.Cmd {
	m.syncDocuments()
	b := m.b
	plain := make([]string, len(targets))
	for i, t := range targets {
		plain[i] = t.Text
	}
	d := m.serverFor(hlsp.DocumentLink)
	if d == nil {
		return m.openTargets(b, plain, split)
	}
	c, uri, t := d.srv.client, d.uri, b.ed.Text()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		links, _ := c.DocumentLinks(ctx, uri) // without links, the text counts
		out := append([]string(nil), plain...)
		for i, target := range targets {
			for _, l := range links {
				from, to := hlsp.Offset(t, l.Range.Start, c.Encoding), hlsp.Offset(t, l.Range.End, c.Encoding)
				if from <= target.Cursor && target.Cursor < to {
					if l, err := c.ResolveLink(ctx, l); err == nil && l.Target != "" {
						out[i] = l.Target
					}
					break
				}
			}
		}
		return lspFileTargets{b, out, split}
	}
}

// openTargets opens each target; the last one is shown.
func (m *Model) openTargets(from *buffer, targets []string, split string) tea.Cmd {
	var dir string
	for _, s := range targets {
		d, err := m.openTarget(from, s, split)
		if err != nil {
			m.fail(err.Error())
			return nil
		}
		if dir == "" {
			dir = d
		}
	}
	m.scroll()
	if dir != "" { // the first directory opens the file picker on it
		return m.filePicker(dir)
	}
	return nil
}

var lineSuffix = regexp.MustCompile(`^(.*?):(\d+)(?::(\d+))?:?$`)

// openTarget opens a URL or a path, which may end in :line or :line:col
// (as compilers print them) or, as a file URI, in #L<line> or #<line>,<col>.
// A directory is not opened but returned, for the file picker.
func (m *Model) openTarget(from *buffer, s, split string) (dir string, err error) {
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		open := m.opts.OpenExternal
		if open == nil {
			open = openExternal
		}
		return "", open(s)
	}
	line, col := 0, 0
	var path string
	if strings.HasPrefix(s, "file://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", err
		}
		frag := strings.TrimPrefix(u.Fragment, "L")
		if l, c, ok := strings.Cut(frag, ","); ok {
			line, _ = strconv.Atoi(l)
			col, _ = strconv.Atoi(c)
		} else {
			line, _ = strconv.Atoi(frag)
		}
		u.Fragment = ""
		path = hlsp.Path(u.String())
	} else {
		path = m.resolvePath(from, s)
		if _, err := os.Stat(path); err != nil {
			if g := lineSuffix.FindStringSubmatch(s); g != nil {
				if p := m.resolvePath(from, g[1]); fileExists(p) {
					path = p
					line, _ = strconv.Atoi(g[2])
					col, _ = strconv.Atoi(g[3])
				}
			}
		}
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return path, nil
	}
	b, err := m.openFile(path)
	if err != nil {
		return "", err
	}
	if split != "" {
		m.split(split == "vsplit")
	}
	m.show(b)
	if line > 0 {
		b.ed.PushJump()
		goToLine(b, line, col)
	}
	return "", nil
}

// goToLine puts b's cursor on a line and column counted from 1 (column 0:
// the line's start), within the text, and has its window show it.
func goToLine(b *buffer, line, col int) {
	t := b.ed.Text()
	l := min(max(line-1, 0), t.LenLines()-1)
	pos := min(t.LineStart(l)+max(col-1, 0), t.LineEnd(l))
	b.ed.SetSelection(text.Single(pos, pos).EnsureInvariants(t))
	b.reveal = true
}

// resolvePath reads a path relative to the file of from, as Helix does,
// with ~ for the home folder.
func (m *Model) resolvePath(from *buffer, s string) string {
	if s == "~" || strings.HasPrefix(s, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			s = filepath.Join(home, s[1:])
		}
	}
	if filepath.IsAbs(s) {
		return filepath.Clean(s)
	}
	dir := m.opts.Root
	if from != nil && from.path != "" {
		dir = filepath.Dir(from.path)
	}
	if dir == "" {
		dir, _ = os.Getwd()
	}
	abs, _ := filepath.Abs(filepath.Join(dir, s))
	return abs
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
