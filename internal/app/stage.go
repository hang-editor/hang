package app

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/diff"
)

// staged is the result of :stage-hunk.
type staged struct {
	n   int
	err error
}

// stageHunk is :stage-hunk: it stages the changes under the selections,
// as the buffer has them, leaving the rest of the file's index entry as
// it was. Unsaved changes are staged too: the index gets the buffer's
// text for those lines.
func (m *Model) stageHunk() tea.Cmd {
	b := m.b
	if b.path == "" {
		m.fail("The buffer has no file to stage")
		return nil
	}
	t := b.ed.Text()
	var lines [][2]int
	for _, r := range b.ed.Selection().Ranges {
		first, last := r.LineRange(t)
		lines = append(lines, [2]int{first, last})
	}
	path, after := b.path, t.String()
	return func() tea.Msg {
		n, err := stageLines(path, after, lines)
		return staged{n, err}
	}
}

// stageLines writes into git's index the hunks between the index's text
// of path and after that touch the given line ranges of after.
func stageLines(path, after string, lines [][2]int) (int, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	dir := filepath.Dir(abs)
	git := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		if err := cmd.Run(); err != nil {
			if msg := strings.TrimSpace(errb.String()); msg != "" {
				return "", fmt.Errorf("git %s: %s", args[0], msg)
			}
			return "", err
		}
		return out.String(), nil
	}
	top, err := git("", "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, err
	}
	top = strings.TrimSpace(top)
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	rel, err := filepath.Rel(top, abs)
	if err != nil {
		return 0, err
	}
	rel, dir = filepath.ToSlash(rel), top
	mode := "100644"
	before := ""
	if entry, _ := git("", "ls-files", "-s", "--", rel); entry != "" {
		mode = strings.Fields(entry)[0]
		if before, err = git("", "show", ":"+rel); err != nil {
			return 0, err
		}
	}
	a, bl := diff.SplitLines(before), diff.SplitLines(after)
	var out []string
	next, n := 0, 0
	for _, h := range diff.CompareLines(a, bl) {
		hit := false
		for _, l := range lines {
			if h.After.Start == h.After.End {
				hit = hit || (h.After.Start >= l[0] && h.After.Start <= l[1]+1)
			} else {
				hit = hit || (h.After.Start <= l[1] && h.After.End > l[0])
			}
		}
		if !hit {
			continue
		}
		out = append(out, a[next:h.Before.Start]...)
		out = append(out, bl[h.After.Start:h.After.End]...)
		next = h.Before.End
		n++
	}
	if n == 0 {
		return 0, nil
	}
	out = append(out, a[next:]...)
	hash, err := git(strings.Join(out, ""), "hash-object", "-w", "--stdin", "--path", rel)
	if err != nil {
		return 0, err
	}
	_, err = git("", "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(hash)+","+rel)
	return n, err
}

func (m *Model) stagedResult(msg staged) {
	switch {
	case msg.err != nil:
		m.fail(msg.err.Error())
	case msg.n == 0:
		m.fail("There are no unstaged changes under any selection")
	case msg.n == 1:
		m.message = "Staged 1 change"
	default:
		m.message = fmt.Sprintf("Staged %d changes", msg.n)
	}
}
