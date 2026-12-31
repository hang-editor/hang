package app

import (
	"math/rand/v2"
	"reflect"
	"sort"
	"testing"

	"github.com/hang-editor/hang/internal/editor"
)

// A line's diagnostics are the same found among those below the
// window's top as among all: long ones from above included.
func TestDiagnosticsBelow(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	plain := func(ds []editor.Diagnostic, from, to int) []editor.Diagnostic {
		var out []editor.Diagnostic
		for _, d := range ds {
			if !(d.From > to || d.To < from || (d.From == to && d.From != d.To)) {
				out = append(out, d)
			}
		}
		return out
	}
	for range 500 {
		var ds []editor.Diagnostic
		for range r.IntN(30) {
			from := r.IntN(200)
			to := from + r.IntN(5)
			if r.IntN(8) == 0 {
				to = from + r.IntN(150) // spanning many lines
			}
			ds = append(ds, editor.Diagnostic{From: from, To: to, Severity: editor.Severity(1 + r.IntN(4))})
		}
		sort.SliceStable(ds, func(a, b int) bool { return ds[a].From < ds[b].From })
		top := r.IntN(200)
		below := diagnosticsBelow(ds, top)
		for from := top; from < 220; from += 1 + r.IntN(10) {
			to := from + r.IntN(10)
			got, _ := diagnosticsIn(below, from, to)
			if want := plain(ds, from, to); !reflect.DeepEqual(got, want) {
				t.Fatalf("top %d, line %d..%d in %v: got %v, want %v", top, from, to, ds, got, want)
			}
		}
	}
}
