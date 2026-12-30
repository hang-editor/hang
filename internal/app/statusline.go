package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
)

// statusElements are what the statusline options can list, as Helix's
// element names where Helix has the element.
var statusElements = []string{
	"mode", "file-name", "file-absolute-path", "file-base-name", "buffer-index",
	"file-modification-indicator", "pending-keys", "spinner", "diagnostics",
	"selections", "primary-selection-length", "file-encoding", "file-line-ending",
	"file-type", "position", "position-percentage", "total-line-numbers",
	"version-control",
}

// The default status line: the mode, the buffer and whether it changed on
// the left; keys, diagnostics, selections and the position on the right.
var (
	defaultStatusLeft   = []string{"mode", "file-name", "buffer-index", "file-modification-indicator"}
	defaultStatusCenter = []string(nil)
	defaultStatusRight  = []string{"pending-keys", "spinner", "diagnostics", "selections", "file-encoding", "position"}
)

// statusOption is a statusline option: element names, separated by commas.
func statusOption(p func(*Model) *[]string) option {
	return option{
		get: func(m *Model) string { return strings.Join(*p(m), ",") },
		set: func(m *Model, v string) error {
			var els []string
			for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
				if !slices.Contains(statusElements, f) {
					return fmt.Errorf("has no element %q; elements are %s", f, strings.Join(statusElements, ", "))
				}
				els = append(els, f)
			}
			*p(m) = els
			return nil
		},
	}
}

// statusText is what an element shows for a window, "" for nothing.
func (m *Model) statusText(el string, w *window, focused bool) string {
	b := w.b
	t := b.ed.Text()
	sel := b.ed.ViewSelection(w.id)
	pos := sel.PrimaryRange().Cursor(t)
	switch el {
	case "file-name":
		return b.name()
	case "file-absolute-path":
		if b.path != "" {
			if abs, err := filepath.Abs(b.path); err == nil {
				return abs
			}
		}
		return b.name()
	case "file-base-name":
		if b.path != "" && b.title == "" && b.term == nil && b.run == "" {
			return filepath.Base(b.path)
		}
		return b.name()
	case "buffer-index":
		if len(m.bufs) > 1 {
			if i := slices.Index(m.bufs, b); i >= 0 {
				return fmt.Sprintf("(%d/%d)", i+1, len(m.bufs))
			}
		}
	case "file-modification-indicator":
		if b.ed.Modified(b.saved) {
			return "[+]"
		}
	case "pending-keys":
		if focused {
			return strings.Join(b.ed.PendingKeys(), " ")
		}
	case "spinner":
		if focused && m.busy != "" {
			return "[plugin running]"
		}
	case "diagnostics":
		if errs, warns := countDiagnostics(b.ed.Diagnostics()); errs+warns > 0 {
			return fmt.Sprintf("●%d ▲%d", errs, warns)
		}
	case "selections":
		if sel.Len() > 1 {
			return fmt.Sprintf("%d/%d sels", sel.Primary+1, sel.Len())
		}
	case "primary-selection-length":
		r := sel.PrimaryRange()
		return fmt.Sprintf("%d sel", uniseg.GraphemeClusterCount(t.Slice(r.From(), r.To())))
	case "file-encoding":
		if e := b.encoding; e != "" && e != encUTF8 {
			return e
		}
	case "file-line-ending":
		if b.cr {
			return "CR"
		}
		if b.ed.LineEnding() == "\r\n" {
			return "CRLF"
		}
		return "LF"
	case "file-type":
		if b.lexer != nil {
			return strings.ToLower(b.lexer.Config().Name)
		}
		return "text"
	case "position":
		return fmt.Sprintf("%d:%d", t.ByteToLine(pos)+1, editor.VisualColumn(t, pos, b.ed.TabWidth())+1)
	case "position-percentage":
		lines := max(t.LenLines(), 1)
		return fmt.Sprintf("%d%%", (t.ByteToLine(pos)+1)*100/lines)
	case "version-control":
		return b.branch
	case "total-line-numbers":
		return fmt.Sprint(t.LenLines())
	}
	return ""
}

// renderStatus draws a window's status line from the statusline options:
// the left elements one space apart, the right ones two, the center ones
// in the middle. The mode shows in the focused window only. A long file
// name loses its start, so the end and the markers stay.
func (m *Model) renderStatus(w *window, focused bool) string {
	st := styleStatus
	if !focused {
		st = styleStatusInactive
	}
	mode := w.b.ed.Mode().Name
	label, ok := modeLabels[mode]
	if !ok {
		label = strings.ToUpper(mode)
	}
	ms, ok := modeStyles[mode]
	if !ok {
		ms = modeStyles["normal"]
	}
	isName := func(el string) bool {
		return strings.HasPrefix(el, "file-") && strings.HasSuffix(el, "name") || el == "file-absolute-path"
	}
	side := func(els []string, sep string, shrink int) (string, int) {
		var sb strings.Builder
		for _, el := range els {
			if el == "mode" {
				if focused {
					sb.WriteString(ms.Render(" " + label + " "))
				}
				continue
			}
			s := m.statusText(el, w, focused)
			if s == "" {
				continue
			}
			if shrink > 0 && isName(el) {
				keep := max(uniseg.StringWidth(s)-shrink-1, 0)
				shrink -= uniseg.StringWidth(s) - keep - 1
				s = "…" + tail(s, keep)
			}
			if el == "pending-keys" {
				sb.WriteString(st.Render(s)) // close to the left, as typed
				continue
			}
			sb.WriteString(st.Render(sep + s))
		}
		return sb.String(), shrink
	}
	render := func(shrink int) (string, string, string) {
		left, shrink := side(m.statusLeft, " ", shrink)
		center, shrink := side(m.statusCenter, " ", shrink)
		right, _ := side(m.statusRight, "  ", shrink)
		if right != "" {
			right += st.Render(" ")
		}
		return left, center, right
	}
	left, center, right := render(0)
	if over := lipgloss.Width(left) + lipgloss.Width(center) + lipgloss.Width(right) + 1 - w.w; over > 0 {
		left, center, right = render(over)
	}
	lw, cw, rw := lipgloss.Width(left), lipgloss.Width(center), lipgloss.Width(right)
	gap := max(w.w-lw-cw-rw, 1)
	before := gap / 2
	if cw > 0 { // the center as near the middle as the sides let it be
		before = min(max((w.w-cw)/2-lw, 1), gap-1)
		before = max(before, 0)
	}
	status := left + st.Render(strings.Repeat(" ", before)) + center + st.Render(strings.Repeat(" ", gap-before)) + right
	if lipgloss.Width(status) > w.w {
		status = ansi.Truncate(status, w.w, "")
	}
	return status
}
