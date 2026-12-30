package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// blameLine is who last changed a line, from git blame.
type blameLine struct {
	hash, author, summary string
	when                  time.Time
}

// blamed is git blame's answer for a version of a buffer; lines is nil
// when the file is not in a git repository.
type blamed struct {
	b       *buffer
	version int
	lines   []blameLine
	err     error
}

// now is the clock relative blame times are measured with.
var now = time.Now

// syncBlame asks git who changed each line of the shown buffer, with its
// unsaved text, when inline blame is on and the buffer changed since the
// last answer; one question at a time.
func (m *Model) syncBlame() tea.Cmd {
	b := m.b
	if !m.inlineBlame || b == nil || b.path == "" || b.blameOff || b.blaming {
		return nil
	}
	v := b.ed.Version()
	if b.blame != nil && b.blameVersion == v {
		return nil
	}
	b.blaming = true
	path, src, format := b.path, b.ed.Text().String(), b.format()
	return func() tea.Msg {
		lines, err := gitBlame(path, src, format)
		return blamed{b, v, lines, err}
	}
}

func (m *Model) blamedResult(msg blamed) {
	b := msg.b
	b.blaming = false
	if msg.err != nil {
		b.blame, b.blameOff = nil, true // not in git, or git is missing
		return
	}
	b.blame, b.blameVersion = msg.lines, msg.version
}

// gitBlame runs git blame on path, with the buffer text src as its
// contents, in the file's format, as git compares them with its copies.
func gitBlame(path, src string, format fileFormat) ([]blameLine, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	contents, err := format.file(src)
	if err != nil {
		contents = src // not encodable: unsaved, so nobody's anyway
	}
	cmd := exec.Command("git", "-C", filepath.Dir(abs), "blame", "--porcelain", "--contents", "-", "--", filepath.Base(abs))
	cmd.Stdin = strings.NewReader(contents)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	lines := parseBlame(string(out), format.cr)
	// In UTF-16 the last line feed's zero byte is a line of its own to git.
	n := strings.Count(src, "\n")
	if !strings.HasSuffix(src, "\n") {
		n++
	}
	return lines[:min(len(lines), n)], nil
}

// parseBlame reads git blame --porcelain: a header per line naming its
// commit, the commit's fields the first time it appears, then the line
// after a tab. In a file whose lines break with lone carriage returns
// (cr), git's line holds several of the buffer's, which share its blame.
func parseBlame(out string, cr bool) []blameLine {
	commits := map[string]*blameLine{}
	var cur *blameLine
	var lines []blameLine
	for _, l := range strings.Split(out, "\n") {
		if content, ok := strings.CutPrefix(l, "\t"); ok {
			n := 1
			if cr {
				n = strings.Count(content, "\r")
				if !strings.HasSuffix(content, "\r") {
					n++
				}
			}
			for range n {
				if cur != nil {
					lines = append(lines, *cur)
				}
			}
			continue
		}
		key, val, _ := strings.Cut(l, " ")
		if len(key) == 40 && strings.Trim(key, "0123456789abcdef") == "" {
			if commits[key] == nil {
				commits[key] = &blameLine{hash: key}
			}
			cur = commits[key]
			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "author":
			cur.author = val
		case "author-time":
			if s, err := strconv.ParseInt(val, 10, 64); err == nil {
				cur.when = time.Unix(s, 0)
			}
		case "summary":
			cur.summary = val
		}
	}
	return lines
}

// blameLabel is the inline blame drawn after line of w, or "": only the
// cursor line of the focused window has one, and only while the blame is
// for the text shown.
func (m *Model) blameLabel(w *window, line int) string {
	b := w.b
	if !m.inlineBlame || w != m.win || b.blame == nil || b.blameVersion != b.ed.Version() || line >= len(b.blame) {
		return ""
	}
	t := b.ed.Text()
	if t.ByteToLine(b.ed.Selection().PrimaryRange().Cursor(t)) != line {
		return ""
	}
	bl := b.blame[line]
	if strings.Trim(bl.hash, "0") == "" {
		return "    Not committed yet"
	}
	return fmt.Sprintf("    %s, %s • %s", bl.author, ago(now().Sub(bl.when)), bl.summary)
}

// ago says how long ago something was, roughly.
func ago(d time.Duration) string {
	unit := func(n int, s string) string {
		if n == 1 {
			return "1 " + s + " ago"
		}
		return fmt.Sprintf("%d %ss ago", n, s)
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return unit(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return unit(int(d/time.Hour), "hour")
	case d < 30*24*time.Hour:
		return unit(int(d/(24*time.Hour)), "day")
	case d < 365*24*time.Hour:
		return unit(int(d/(30*24*time.Hour)), "month")
	}
	return unit(int(d/(365*24*time.Hour)), "year")
}
