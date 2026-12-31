package app

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/diff"
	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
)

// stamp is what hang last saw of a buffer's file on disk.
type stamp struct {
	exists bool
	mod    time.Time
	size   int64
}

func stampOf(path string) stamp {
	if path == "" {
		return stamp{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return stamp{}
	}
	return stamp{true, info.ModTime(), info.Size()}
}

type diskTick struct{}

// diskChecked carries what the files of the buffers look like now, with
// what hang knew when it looked, so a write in between is not mistaken
// for a change made elsewhere.
type diskChecked struct {
	bufs   []*buffer
	before []stamp
	now    []stamp
}

func (m *Model) tickDisk() tea.Cmd {
	every := m.opts.DiskPoll
	if every <= 0 {
		return nil
	}
	return tea.Tick(every, func(time.Time) tea.Msg { return diskTick{} })
}

// checkDisk looks at the files of all buffers, away from the update loop.
func (m *Model) checkDisk() tea.Cmd {
	msg := diskChecked{}
	var paths []string
	for _, b := range m.bufs {
		if b.path != "" {
			msg.bufs = append(msg.bufs, b)
			msg.before = append(msg.before, b.stamp)
			paths = append(paths, b.path)
		}
	}
	return func() tea.Msg {
		for _, p := range paths {
			msg.now = append(msg.now, stampOf(p))
		}
		return msg
	}
}

// diskChecked reloads buffers whose files changed elsewhere when they have
// no changes of their own, and warns about the others.
func (m *Model) diskChecked(msg diskChecked) {
	var notes []string
	for i, b := range msg.bufs {
		now := msg.now[i]
		if m.bufferIndex(b) < 0 || b.stamp != msg.before[i] || now == b.stamp {
			continue
		}
		was := b.stamp
		b.stamp = now
		name := filepath.Base(b.path)
		switch {
		case !now.exists:
			m.filesChanged(hlsp.FileChange{Path: b.path, Type: lsp.Deleted})
			notes = append(notes, name+" was deleted on disk")
			continue
		case was.exists:
			m.filesChanged(hlsp.FileChange{Path: b.path, Type: lsp.Changed})
		default:
			m.filesChanged(hlsp.FileChange{Path: b.path, Type: lsp.Created})
		}
		if b.ed.Modified(b.saved) {
			b.changedElsewhere = true
			notes = append(notes, name+" changed on disk; :reload discards your changes, :w! keeps them")
			continue
		}
		if err := m.reload(b); err != nil {
			notes = append(notes, err.Error())
		} else {
			notes = append(notes, "reloaded "+name)
		}
	}
	if len(notes) > 0 {
		m.message = strings.Join(notes, "; ")
	}
}

// reload replaces a buffer's text with its file's, as one undoable change
// that touches only what differs, so selections and the view stay put.
func (m *Model) reload(b *buffer) error {
	if b.path == "" {
		return fmt.Errorf("the buffer has no file")
	}
	contents, enc, exists, err := readFile(b.path, cmp.Or(b.charset, b.config["charset"]))
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%s does not exist", filepath.Base(b.path))
	}
	stamp := stampOf(b.path)
	contents, cr := fromCR(contents, b.config["end_of_line"])
	b.ed.Commit()
	old := b.ed.Text().String()
	if old != contents {
		// refused while a shell command runs: the file stays changed
		// elsewhere, to be reloaded later
		if err := b.ed.ApplyEdits(lineEdits(old, contents)); err != nil {
			return err
		}
		b.ed.Commit()
	}
	b.stamp, b.changedElsewhere = stamp, false
	b.encoding, b.cr = enc, cr
	b.saved = b.ed.Revision()
	m.dropRecovery(b)
	b.baseState = baseUnknown
	return nil
}

// lineEdits are the edits that turn old into nu, one for each run of
// changed lines, so that what lies between them, and the cursor and
// marks there, stay where they are. Within a run only what differs is
// replaced.
func lineEdits(old, nu string) []text.Edit {
	a, b := diff.SplitLines(old), diff.SplitLines(nu)
	offsets := func(lines []string) []int {
		out := make([]int, len(lines)+1)
		for i, l := range lines {
			out[i+1] = out[i] + len(l)
		}
		return out
	}
	ao, bo := offsets(a), offsets(b)
	var edits []text.Edit
	for _, h := range diff.CompareLines(a, b) {
		from, to := ao[h.Before.Start], ao[h.Before.End]
		f, t, insert := differing(old[from:to], nu[bo[h.After.Start]:bo[h.After.End]])
		edits = append(edits, text.Edit{From: from + f, To: from + t, Text: insert})
	}
	return edits
}

// differing returns the span of old to replace, and its replacement, to
// turn old into nu: what lies between their common prefix and suffix.
// Offsets are in bytes and fall on rune boundaries.
func differing(a, b string) (from, to int, insert string) {
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	for p > 0 && p < len(a) && !utf8.RuneStart(a[p]) {
		p--
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	for s > 0 && !utf8.RuneStart(a[len(a)-s]) {
		s--
	}
	return p, len(a) - s, b[p : len(b)-s]
}

// reloadCommand runs :reload and :reload-all.
func (m *Model) reloadCommand(all bool) {
	bufs := []*buffer{m.b}
	if all {
		bufs = m.bufs
	}
	n := 0
	for _, b := range bufs {
		if b.path == "" {
			continue
		}
		if err := m.reload(b); err != nil {
			m.fail(err.Error())
			return
		}
		n++
	}
	m.message = "reloaded " + counted(n, "buffer", "buffers")
}
