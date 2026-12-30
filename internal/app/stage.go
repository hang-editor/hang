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
	n       int
	unstage bool
	err     error
}

// stageHunk is :stage-hunk (and, with unstage, :unstage-hunk): it stages the changes under the selections,
// as the buffer has them, leaving the rest of the file's index entry as
// it was. Unsaved changes are staged too: the index gets the buffer's
// text for those lines.
func (m *Model) stageHunk(unstage bool) tea.Cmd {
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
	path, after, cr := b.path, t.String(), b.cr
	return func() tea.Msg {
		n, err := stageLines(path, after, lines, unstage, cr)
		return staged{n, unstage, err}
	}
}

// stageLines writes into git's index the hunks between the index's text
// of path and after that touch the given line ranges of after; with
// unstage, it takes back the staged hunks (between HEAD and the index)
// at those lines instead. With cr, the file breaks lines with carriage
// returns, which git's copies have and after holds as line feeds.
func stageLines(path, after string, lines [][2]int, unstage, cr bool) (int, error) {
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
	lf := func(s string) string {
		if cr {
			s, _ = fromCR(s, "cr")
		}
		return s
	}
	before = lf(before)
	index, buf := diff.SplitLines(before), diff.SplitLines(after)
	var out []string
	n := 0
	if !unstage {
		out, n = applyHunks(index, buf, func(h diff.Hunk) bool { return touches(h.After, lines) })
	} else {
		head := ""
		inHead := true
		if head, err = git("", "show", "HEAD:"+rel); err != nil {
			head, inHead = "", false
		}
		head = lf(head)
		// The selected lines of the buffer, as lines of the index.
		toIndex := diff.CompareLines(index, buf)
		var mapped [][2]int
		for _, l := range lines {
			mapped = append(mapped, [2]int{indexLine(toIndex, l[0], false), indexLine(toIndex, l[1], true)})
		}
		out, n = applyHunks(index, diff.SplitLines(head), func(h diff.Hunk) bool { return touches(h.Before, mapped) })
		if n > 0 && !inHead && strings.Join(out, "") == "" {
			_, err = git("", "rm", "--cached", "-q", "--", rel)
			return n, err
		}
	}
	if n == 0 {
		return 0, nil
	}
	staged := strings.Join(out, "")
	if cr {
		staged = toCR(staged)
	}
	hash, err := git(staged, "hash-object", "-w", "--stdin", "--path", rel)
	if err != nil {
		return 0, err
	}
	_, err = git("", "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(hash)+","+rel)
	return n, err
}

// reloadBases has every buffer load its gutter's base again, after the
// index changed.
func (m *Model) reloadBases() {
	if m.tree != nil { // its git marks too
		m.tree.build()
	}
	for _, b := range m.bufs {
		if b.baseState == baseLoading {
			b.baseStale = true // its answer is older than the change
		} else {
			b.baseState = baseUnknown
		}
	}
}

func (m *Model) stagedResult(msg staged) {
	if msg.err == nil && msg.n > 0 {
		m.reloadBases()
	}
	switch {
	case msg.err != nil:
		m.fail(msg.err.Error())
	case msg.n == 0 && msg.unstage:
		m.fail("There are no staged changes under any selection")
	case msg.n == 0:
		m.fail("There are no unstaged changes under any selection")
	default:
		verb, plural := "Staged", "s"
		if msg.unstage {
			verb = "Unstaged"
		}
		if msg.n == 1 {
			plural = ""
		}
		m.message = fmt.Sprintf("%s %d change%s", verb, msg.n, plural)
	}
}

// applyHunks returns a with the hunks turning it into b applied where pick
// says so, and how many were.
func applyHunks(a, b []string, pick func(diff.Hunk) bool) ([]string, int) {
	var out []string
	next, n := 0, 0
	for _, h := range diff.CompareLines(a, b) {
		if !pick(h) {
			continue
		}
		out = append(out, a[next:h.Before.Start]...)
		out = append(out, b[h.After.Start:h.After.End]...)
		next = h.Before.End
		n++
	}
	return append(out, a[next:]...), n
}

// touches reports whether the lines r meet one of the inclusive line
// ranges; an empty r meets a range it borders.
func touches(r diff.Lines, lines [][2]int) bool {
	for _, l := range lines {
		if r.Start == r.End {
			if r.Start >= l[0] && r.Start <= l[1]+1 {
				return true
			}
		} else if r.Start <= l[1] && r.End > l[0] {
			return true
		}
	}
	return false
}

// indexLine maps a line of after to the line of before it came from, by
// the hunks turning before into after: a changed line to its hunk's first
// (or, for end, last) line before.
func indexLine(hunks []diff.Hunk, line int, end bool) int {
	shift := 0
	for _, h := range hunks {
		if line < h.After.Start {
			break
		}
		if line < h.After.End {
			if end {
				return max(h.Before.End-1, h.Before.Start)
			}
			return h.Before.Start
		}
		shift = h.Before.End - h.After.End
	}
	return line + shift
}
