package app

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/recovery"
	"github.com/hang-editor/hang/internal/text"
)

// recoveryInterval is how often unsaved buffers are copied.
const recoveryInterval = 2 * time.Second

// recoveryTick asks for unsaved buffers to be copied.
type recoveryTick struct{}

// recoveryWritten reports copies written in the background.
type recoveryWritten struct {
	results []recoveryResult
}

type recoveryResult struct {
	b       *buffer
	version int
	err     error
}

func (m *Model) tickRecovery() tea.Cmd {
	if m.opts.RecoveryDir == "" {
		return nil
	}
	return tea.Tick(recoveryInterval, func(time.Time) tea.Msg { return recoveryTick{} })
}

// checkRecovery looks for a copy left of path by a session that ended
// without saving, and offers it. A copy equal to the file is removed.
func (m *Model) checkRecovery(b *buffer) {
	dir := m.opts.RecoveryDir
	if dir == "" || b.path == "" {
		return
	}
	e, ok, err := recovery.Find(dir, b.path)
	switch {
	case errors.Is(err, recovery.ErrDamaged):
		b.damaged = true
		m.fail(fmt.Sprintf("the recovery copy of %s is damaged and cannot be restored: :recover-discard deletes it", b.name()))
	case err != nil:
		m.fail("recovery: " + err.Error())
	case !ok:
	case e.Live():
		b.offer = &e
		m.fail(fmt.Sprintf("%s is being edited in another hang (process %d)", b.name(), e.PID))
	case e.Text == b.ed.Text().String():
		recovery.Remove(dir, b.path)
	default:
		b.offer = &e
		m.fail(fmt.Sprintf("unsaved changes to %s from %s were recovered: :recover restores them, :recover-discard deletes them",
			b.name(), e.Written.Local().Format("Jan 2 15:04")))
	}
}

// saveRecovery copies buffers changed since their last copy, in the
// background, one batch at a time.
func (m *Model) saveRecovery() tea.Cmd {
	if m.recovering {
		return nil
	}
	dir := m.opts.RecoveryDir
	type job struct {
		b          *buffer
		path, text string
		version    int
	}
	var jobs []job
	for _, b := range m.bufs {
		if b.path == "" || b.offer != nil {
			continue // nameless, or a leftover copy is still to be decided on
		}
		if !b.ed.Modified(b.saved) {
			m.dropRecovery(b)
			continue
		}
		if v := b.ed.Version(); v != b.recovered {
			jobs = append(jobs, job{b, b.path, b.ed.Text().String(), v})
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	m.recovering = true
	return func() tea.Msg {
		var res []recoveryResult
		for _, j := range jobs {
			res = append(res, recoveryResult{j.b, j.version, recovery.Write(dir, j.path, j.text)})
		}
		return recoveryWritten{res}
	}
}

func (m *Model) recoveryWritten(msg recoveryWritten) {
	m.recovering = false
	for _, r := range msg.results {
		b := r.b
		if r.err != nil {
			if b.recoverErr == nil && !m.isError {
				m.fail("recovery: " + r.err.Error())
			}
			b.recoverErr = r.err
			continue
		}
		b.recoverErr = nil
		b.recovered, b.onDisk = r.version, true
		if !b.ed.Modified(b.saved) || !m.isOpen(b) {
			m.dropRecovery(b) // saved or closed while the copy was written
		}
	}
}

// dropRecovery removes a buffer's copy, as after saving it.
func (m *Model) dropRecovery(b *buffer) {
	if !b.onDisk || m.opts.RecoveryDir == "" {
		return
	}
	recovery.Remove(m.opts.RecoveryDir, b.path)
	b.onDisk, b.recovered = false, -1
}

func (m *Model) isOpen(b *buffer) bool {
	for _, o := range m.bufs {
		if o == b {
			return true
		}
	}
	return false
}

// recover replaces the shown buffer's text with its recovered copy, as one
// change that undo takes back.
func (m *Model) recover() {
	b := m.b
	if b.damaged {
		m.fail(fmt.Sprintf("the recovery copy of %s is damaged and cannot be restored: :recover-discard deletes it", b.name()))
		return
	}
	if b.offer == nil {
		m.fail("nothing to recover for " + b.name())
		return
	}
	if b.offer.Live() {
		m.fail(fmt.Sprintf("process %d is still editing %s", b.offer.PID, b.name()))
		return
	}
	t := b.ed.Text()
	if err := b.ed.ApplyEdits([]text.Edit{{From: 0, To: t.Len(), Text: b.offer.Text}}); err != nil {
		m.fail(err.Error())
		return
	}
	b.ed.Commit()
	b.offer, b.onDisk = nil, true // the old copy stays until the new one replaces it
	m.message = "recovered " + b.name()
}

func (m *Model) discardRecovery() {
	b := m.b
	if b.offer == nil && !b.damaged {
		m.fail("nothing to discard for " + b.name())
		return
	}
	if b.offer != nil && b.offer.Live() {
		m.fail(fmt.Sprintf("process %d is still editing %s", b.offer.PID, b.name()))
		return
	}
	if err := recovery.Remove(m.opts.RecoveryDir, b.path); err != nil {
		m.fail(err.Error())
		return
	}
	b.offer, b.damaged = nil, false
	m.message = "recovery copy deleted"
}
