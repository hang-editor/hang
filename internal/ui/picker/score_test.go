package picker

import (
	"fmt"
	"testing"
)

// Scorer matches as Score does.
func TestScorer(t *testing.T) {
	for _, c := range []struct{ query, s string }{{"wd1", "word1"}, {"Wd", "word"}, {"Wd", "Word"}, {"", "x"}, {"zz", "word"}} {
		s1, ok1 := Score(c.query, c.s)
		s2, ok2 := Scorer(c.query)(c.s)
		if s1 != s2 || ok1 != ok2 {
			t.Errorf("%q in %q: Score %d %v, Scorer %d %v", c.query, c.s, s1, ok1, s2, ok2)
		}
	}
	if _, ok := Score("zz", "word"); ok {
		t.Error("zz matches word")
	}
}

// BenchmarkScorer filters 50,000 completions by what was typed, as the
// completion menu does on every key (5.3 ms; 7.9 ms reading the query and
// allocating the matcher's memory for each).
func BenchmarkScorer(b *testing.B) {
	words := make([]string, 50000)
	for i := range words {
		words[i] = fmt.Sprintf("word%d", i)
	}
	for b.Loop() {
		score := Scorer("wrd1")
		for _, w := range words {
			score(w)
		}
	}
}
