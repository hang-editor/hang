package text

import "github.com/rivo/uniseg"

// Fit shortens plain text to width columns, ending it in … when it is
// longer. It cuts between graphemes, so that a letter keeps its accents.
func Fit(s string, width int) string {
	if uniseg.StringWidth(s) <= width {
		return s
	}
	out, w := "", 0
	state := -1
	for rest := s; rest != ""; {
		var g string
		var gw int
		g, rest, gw, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if w+gw+1 > width {
			break
		}
		out += g
		w += gw
	}
	return out + "…"
}

// FitEnd shortens plain text to width columns from its start, beginning
// it with … when it is longer, so that its end shows: the end of a path.
func FitEnd(s string, width int) string {
	if uniseg.StringWidth(s) <= width {
		return s
	}
	var gs []string
	state := -1
	for rest := s; rest != ""; {
		var g string
		g, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		gs = append(gs, g)
	}
	out, w := "", 0
	for i := len(gs) - 1; i >= 0; i-- {
		gw := uniseg.StringWidth(gs[i])
		if w+gw+1 > width {
			break
		}
		out = gs[i] + out
		w += gw
	}
	return "…" + out
}
