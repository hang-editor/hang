package editor

import "code.knabel.dev/zirric-lang/hang/internal/text"

// Views: a buffer shown in several windows has a selection for each. The
// program names views with ids; the active view's selection is the
// editor's selection, and the others follow every change, as in Helix.

// View returns the id of the active view; a new editor's is 0.
func (e *Editor) View() int { return e.view }

// SwitchView makes id the active view. A view seen for the first time
// starts with the selection of the active one, as a split does.
func (e *Editor) SwitchView(id int) {
	if id == e.view {
		return
	}
	if e.views == nil {
		e.views = map[int]text.Selection{}
	}
	e.views[e.view] = e.sel
	if s, ok := e.views[id]; ok {
		e.sel = s.EnsureInvariants(e.text)
		delete(e.views, id)
	}
	e.view = id
}

// ViewSelection returns the selection of a view; one never seen has the
// active view's.
func (e *Editor) ViewSelection(id int) text.Selection {
	if s, ok := e.views[id]; ok && id != e.view {
		return s
	}
	return e.sel
}

// CloseView forgets a view other than the active one.
func (e *Editor) CloseView(id int) {
	if id != e.view {
		delete(e.views, id)
	}
}

// mapViews moves the other views' selections through a change.
func (e *Editor) mapViews(c text.ChangeSet) {
	for id, s := range e.views {
		e.views[id] = s.Map(c).EnsureInvariants(e.text)
	}
}
