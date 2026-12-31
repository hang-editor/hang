package editor

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// slowFit is optimalFit trying every start for every line, as it did
// before it stopped looking back once a line overflowed too far.
func slowFit(words []twWord, lineWidths []int) [][]twWord {
	n := len(words)
	if n == 0 {
		return [][]twWord{nil}
	}
	widths := make([]float64, n+1)
	for i, w := range words {
		widths[i+1] = widths[i] + float64(w.width) + float64(displayWidth(w.whitespace))
	}
	defaultWidth := float64(lineWidths[len(lineWidths)-1])
	cost := make([]float64, n+1)
	prev := make([]int, n+1)
	lineNo := make([]int, n+1)
	for j := 1; j <= n; j++ {
		cost[j] = math.Inf(1)
		for i := 0; i < j; i++ {
			lw := defaultWidth
			if lineNo[i] < len(lineWidths) {
				lw = float64(lineWidths[lineNo[i]])
			}
			target := math.Max(lw, 1)
			width := widths[j] - widths[i] - float64(displayWidth(words[j-1].whitespace))
			c := cost[i] + 1000
			switch {
			case width > target:
				c += (width - target) * 2500
			case j < n:
				gap := target - width
				c += gap * gap
			case i+1 == j && width < target/4:
				c += 25
			}
			if c < cost[j] {
				cost[j], prev[j] = c, i
			}
		}
		lineNo[j] = lineNo[prev[j]] + 1
	}
	var out [][]twWord
	for pos := n; pos > 0; pos = prev[pos] {
		out = append(out, words[prev[pos]:pos])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// Filling a paragraph breaks its lines where trying every start would.
func TestOptimalFitMatchesTheFullSearch(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range 3000 {
		var words []twWord
		for range r.Intn(250) {
			w := strings.Repeat("x", 1+r.Intn(14))
			ws := strings.Repeat(" ", r.Intn(3))
			words = append(words, twWord{w, ws, len(w)})
		}
		widths := []int{1 + r.Intn(40)}
		if r.Intn(2) == 0 {
			widths = append(widths, 1+r.Intn(40))
		}
		got, want := fmt.Sprint(optimalFit(words, widths)), fmt.Sprint(slowFit(words, widths))
		if got != want {
			t.Fatalf("widths %v, words %v:\ngot  %s\nwant %s", widths, words, got, want)
		}
	}
}

// BenchmarkReflow fills 10,000 lines of text as one paragraph (33 ms):
// each line's start is looked for among the words of about a line back.
// Trying every earlier word took 42 s.
func BenchmarkReflow(b *testing.B) {
	s := strings.Repeat("the quick brown fox jumps over the lazy dog again\n", 10_000)
	for b.Loop() {
		Reflow(s, 80)
	}
}
