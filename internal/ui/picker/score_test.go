package picker

import (
	"fmt"
	"slices"
	"strings"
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

// BenchmarkPickerType types "mod file" a key at a time in a picker of
// 200,000 files, as in a large project's file picker; one op is all 8
// keys (280 ms, 35 ms a key). Each key matches among what the last
// matched, without the highlights only shown rows need, and sorts
// without reflection; matching every item in full took 820 ms.
func BenchmarkPickerType(b *testing.B) {
	items := make([]Item, 200000)
	for i := range items {
		items[i] = Item{Label: fmt.Sprintf("src/module%d/sub%d/file%d.go", i%300, i%17, i)}
	}
	p := New("Files")
	p.SetItems(items)
	query := "mod file"
	for b.Loop() {
		p.SetQuery("")
		for n := 1; n <= len(query); n++ {
			p.SetQuery(query[:n])
		}
	}
}

// A query typed a key at a time, deleted from and typed into in the
// middle, shows what the same query shows typed at once: narrowing among
// the last matches loses none.
func TestNarrowingKeepsMatches(t *testing.T) {
	dirs := []string{"src", "Docs", "internal/app", "cmd", "tools"}
	names := []string{"main", "Model", "picker", "file", "helix", "rope", "render"}
	var items []Item
	for i := 0; i < 400; i++ {
		items = append(items, Item{Label: fmt.Sprintf("%s/%s_%d.go", dirs[i%5], names[i%7], i)})
	}
	p := New("Files")
	p.SetItems(items)
	for _, k := range strings.Fields("p i c backspace backspace backspace M o d space 1 2 backspace 3 left left left e right right right space d o c s backspace backspace backspace backspace e") {
		p.Key(k)
		fresh := New("Files")
		fresh.SetItems(items)
		fresh.SetQuery(p.Query())
		if got, want := p.Matches(), fresh.Matches(); !slices.Equal(got, want) {
			t.Fatalf("after %q, query %q: %d matches, want %d", k, p.Query(), len(got), len(want))
		}
	}
	// New items, as a file picker's list fills, are all matched again.
	p.SetQuery("Mode 1")
	more := append(items, Item{Label: "Docs/Model_1000.go"})
	p.SetItems(more)
	p.SetQuery("Mode 10")
	if got := p.Matches(); !slices.Contains(got, "Docs/Model_1000.go") {
		t.Errorf("a new item is not matched: %v", got)
	}
}
