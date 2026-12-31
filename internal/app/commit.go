package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// committed is the result of git commit.
type committed struct {
	b   *buffer // the message buffer, nil for :commit <message>
	out string
	err error
}

// commitDir is the folder git runs in for :commit: the shown file's, else
// the workspace's.
func (m *Model) commitDir() string {
	if m.b.path != "" && m.b.commitIn == "" {
		return filepath.Dir(m.b.path)
	}
	if m.opts.Root != "" {
		return m.opts.Root
	}
	dir, _ := os.Getwd()
	return dir
}

// commit is :commit [message]: with a message it commits what is staged;
// without, it opens the message in a buffer, which commits when written.
func (m *Model) commit(args []string) tea.Cmd {
	dir := m.commitDir()
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return "", fmt.Errorf("git %s: %s", args[0], msg)
		}
		return string(out), nil
	}
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		m.fail("Not in a git repository")
		return nil
	}
	top = strings.TrimSpace(top)
	if len(args) > 0 {
		msg := strings.Join(args, " ")
		return func() tea.Msg {
			out, err := exec.Command("git", "-C", top, "commit", "-m", msg).CombinedOutput()
			return committed{nil, string(out), commitErr(out, err)}
		}
	}
	staged, err := git("diff", "--cached", "--name-status")
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	if strings.TrimSpace(staged) == "" {
		m.fail("Nothing is staged: stage changes with :stage-hunk or alt+s in space g")
		return nil
	}
	path, err := git("rev-parse", "--path-format=absolute", "--git-path", "COMMIT_EDITMSG")
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	path = strings.TrimSpace(path)
	var text strings.Builder
	text.WriteString("\n# Write the message above. :w commits, :buffer-close! cancels.\n# Lines starting with # are left out.\n#\n# Staged:\n")
	for _, line := range strings.Split(strings.TrimSpace(staged), "\n") {
		text.WriteString("#\t" + strings.Replace(line, "\t", "  ", 1) + "\n")
	}
	if err := os.WriteFile(path, []byte(text.String()), 0o644); err != nil {
		m.fail(err.Error())
		return nil
	}
	for _, b := range m.bufs { // an earlier message buffer starts over
		if b.commitIn != "" {
			m.on(b, func() { m.closeBuffer(true) })
		}
	}
	b, err := m.openFile(path)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	b.commitIn = top
	m.show(b)
	m.message = "Write the commit message, then :w"
	return nil
}

// commitWritten commits once a message buffer was written.
func (m *Model) commitWritten() tea.Cmd {
	b := m.commitPending
	if b == nil {
		return nil
	}
	m.commitPending = nil
	path, top := b.path, b.commitIn
	return func() tea.Msg {
		out, err := exec.Command("git", "-C", top, "commit", "--cleanup=strip", "-F", path).CombinedOutput()
		return committed{b, string(out), commitErr(out, err)}
	}
}

func commitErr(out []byte, err error) error {
	if err == nil {
		return nil
	}
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return fmt.Errorf("git commit: %s", msg)
	}
	return err
}

func (m *Model) committedResult(msg committed) {
	if msg.b != nil { // git rewrites the message file, even when it fails
		msg.b.stamp = stampOf(msg.b.path)
	}
	if msg.err != nil {
		m.fail(msg.err.Error())
		return
	}
	if msg.b != nil && m.bufferIndex(msg.b) >= 0 {
		m.on(msg.b, func() { m.closeBuffer(true) })
	}
	first, _, _ := strings.Cut(strings.TrimSpace(msg.out), "\n")
	m.message = first
	m.reloadBases() // committing can change the index (hooks)
}
