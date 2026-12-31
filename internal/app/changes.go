package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/diff"
)

// The diff base of a buffer goes from unknown to loading to known; a save
// makes it unknown again, since the file may have just been added to git.
const (
	baseUnknown = iota
	baseLoading
	baseKnown
)

// baseLoaded carries a file's text in git's index, or none, and the
// branch checked out where it is.
type baseLoaded struct {
	b      *buffer
	text   *string
	branch string
}

// diffed carries a buffer's changes against its base.
type diffed struct {
	b       *buffer
	hunks   []diff.Hunk
	version int
}

// gitBase returns path's text in git's index, which the gutter compares
// with (so staged changes lose their marks), or nil when it is not in a
// repository or not tracked.
func gitBase(path string) *string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	cmd := exec.Command("git", "-C", filepath.Dir(abs), "show", ":./"+filepath.Base(abs))
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	s := string(out)
	return &s
}

// gitBranch is the branch checked out in path's repository, the short
// commit when none is, or "" outside a repository.
func gitBranch(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(abs)
	if out, err := exec.Command("git", "-C", dir, "symbolic-ref", "--short", "-q", "HEAD").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

// syncDiff loads the shown buffer's base and compares its text with it,
// one comparison at a time, as with highlighting.
func (m *Model) syncDiff() tea.Cmd {
	b := m.b
	if b == nil || b.path == "" {
		return nil
	}
	switch b.baseState {
	case baseUnknown:
		b.baseState = baseLoading
		path := b.path
		return func() tea.Msg { return baseLoaded{b, gitBase(path), gitBranch(path)} }
	case baseLoading:
		return nil
	}
	v := b.ed.Version()
	if b.base == nil || b.diffing || b.diffed == v {
		return nil
	}
	b.diffing = true
	base, src := *b.base, b.ed.Text().String()
	return func() tea.Msg { return diffed{b, diff.Compare(base, src), v} }
}

func (m *Model) baseLoaded(msg baseLoaded) {
	b := msg.b
	if msg.text != nil { // git holds the file's bytes
		s := b.format().text(*msg.text)
		msg.text = &s
	}
	b.baseState, b.base, b.diffed, b.branch = baseKnown, msg.text, -1, msg.branch
	if b.baseStale { // the index changed while loading: load again
		b.baseState, b.baseStale = baseUnknown, false
	}
	if b.base == nil {
		b.ed.SetDiff(nil)
	}
}

func (m *Model) diffedResult(msg diffed) {
	b := msg.b
	b.diffing = false
	if b.base == nil {
		return // the base went away while comparing
	}
	// A result for an older version is still closer than none; the next
	// sync compares again.
	b.diffed = msg.version
	b.ed.SetDiff(msg.hunks)
}

// changeMarks returns the gutter mark of each line in [from, to).
func changeMarks(hunks []diff.Hunk, from, to int) map[int]diff.Kind {
	marks := map[int]diff.Kind{}
	for _, h := range hunks {
		if h.After.End < from || h.After.Start >= to {
			continue
		}
		if h.Kind() == diff.Deleted {
			marks[h.After.Start] = diff.Deleted
			continue
		}
		for l := max(h.After.Start, from); l < min(h.After.End, to); l++ {
			marks[l] = h.Kind()
		}
	}
	return marks
}

// literalPaths has git take the paths of cmd as file names, not as
// patterns: a file named *.txt stands for itself, not for every text
// file.
func literalPaths(cmd *exec.Cmd) {
	cmd.Env = append(os.Environ(), "GIT_LITERAL_PATHSPECS=1")
}
