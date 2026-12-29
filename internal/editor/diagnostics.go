package editor

import (
	"sort"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// Severity of a diagnostic, as in LSP: 1 is the most severe.
type Severity int

const (
	SeverityError Severity = iota + 1
	SeverityWarning
	SeverityInfo
	SeverityHint
)

// Diagnostic is a problem a language server found in the text.
type Diagnostic struct {
	From, To int
	Severity Severity
	Message  string
	Source   string
}

// SetDiagnostics replaces the diagnostics; the program sets them as servers
// report them. Until the next report they move with the edits.
func (e *Editor) SetDiagnostics(ds []Diagnostic) {
	ds = append([]Diagnostic(nil), ds...)
	n := e.text.Len()
	for i := range ds {
		ds[i].From = max(0, min(ds[i].From, n))
		ds[i].To = max(ds[i].From, min(ds[i].To, n))
	}
	sort.SliceStable(ds, func(a, b int) bool { return ds[a].From < ds[b].From })
	e.diags = ds
}

// Diagnostics returns the diagnostics, ordered by where they start.
func (e *Editor) Diagnostics() []Diagnostic { return e.diags }

func (e *Editor) mapDiagnostics(c text.ChangeSet) {
	for i := range e.diags {
		d := &e.diags[i]
		d.From = c.MapPos(d.From, text.After)
		d.To = max(d.From, c.MapPos(d.To, text.Before))
	}
}

// gotoDiag selects a diagnostic, as Helix's goto_*_diag commands do.
func (e *Editor) gotoDiag(which string) {
	ds := e.diags
	if len(ds) == 0 {
		return
	}
	cursor := e.sel.PrimaryRange().Cursor(e.text)
	var d *Diagnostic
	switch which {
	case "next":
		for i := range ds {
			if ds[i].From > cursor {
				d = &ds[i]
				break
			}
		}
		if d == nil {
			d = &ds[0] // wrap around
		}
	case "prev":
		for i := len(ds) - 1; i >= 0; i-- {
			if ds[i].From < cursor {
				d = &ds[i]
				break
			}
		}
		if d == nil {
			d = &ds[len(ds)-1]
		}
		e.SetSelection(text.Single(d.To, d.From))
		return
	case "first":
		d = &ds[0]
	case "last":
		d = &ds[len(ds)-1]
	}
	e.SetSelection(text.Single(d.From, d.To))
}

var (
	GotoNextDiag  = &Action{Name: "goto_next_diag", Help: "Goto next diagnostic", Repeatable: true, Run: func(e *Editor, c Ctx) { e.gotoDiag("next") }}
	GotoPrevDiag  = &Action{Name: "goto_prev_diag", Help: "Goto previous diagnostic", Repeatable: true, Run: func(e *Editor, c Ctx) { e.gotoDiag("prev") }}
	GotoFirstDiag = &Action{Name: "goto_first_diag", Help: "Goto first diagnostic", Run: func(e *Editor, c Ctx) { e.gotoDiag("first") }}
	GotoLastDiag  = &Action{Name: "goto_last_diag", Help: "Goto last diagnostic", Run: func(e *Editor, c Ctx) { e.gotoDiag("last") }}
)
