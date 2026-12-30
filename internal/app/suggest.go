package app

import "strings"

// didYouMean is " (did you mean x?)" for the name closest to a mistyped
// one, when one is close enough to be a typo, else "".
func didYouMean(name string, names []string) string {
	best, bestDist := "", -1
	for _, n := range names {
		d := editDistance(strings.ToLower(name), strings.ToLower(n))
		if bestDist < 0 || d < bestDist {
			best, bestDist = n, d
		}
	}
	// Close: a few edits, fewer than a third of the name.
	if bestDist < 0 || bestDist > 3 || bestDist*3 > len([]rune(best)) {
		return ""
	}
	return " (did you mean " + best + "?)"
}

// editDistance is the number of edits from a to b, in runes: inserting,
// deleting or changing one, or swapping two next to each other (the
// optimal string alignment distance), the usual typos.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
