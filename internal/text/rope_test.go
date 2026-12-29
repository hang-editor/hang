package text

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestRopeBasics(t *testing.T) {
	r := NewRope("one\ntwo\r\nthree")
	if got := r.String(); got != "one\ntwo\r\nthree" {
		t.Fatalf("String = %q", got)
	}
	if r.LenLines() != 3 {
		t.Fatalf("LenLines = %d", r.LenLines())
	}
	for line, want := range []string{"one", "two", "three"} {
		if got := r.Slice(r.LineStart(line), r.LineEnd(line)); got != want {
			t.Errorf("line %d = %q, want %q", line, got, want)
		}
	}
	if r.ByteToLine(4) != 1 || r.ByteToLine(3) != 0 || r.ByteToLine(r.Len()) != 2 {
		t.Errorf("ByteToLine wrong")
	}
	if NewRope("").LenLines() != 1 || NewRope("a\n").LenLines() != 2 {
		t.Errorf("LenLines of edge cases wrong")
	}
}

func TestRopeEditsMatchStrings(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	pieces := []string{"a", "bc", "\n", "\r\n", "é", "日本", "🙂", "word ", strings.Repeat("x", 700), strings.Repeat("ü\n", 400)}
	want := ""
	r := NewRope("")
	for i := 0; i < 3000; i++ {
		start := runeBoundary(want, rng.Intn(len(want)+1))
		end := runeBoundary(want, start+rng.Intn(len(want)-start+1))
		if rng.Intn(3) == 0 {
			end = start
		}
		ins := pieces[rng.Intn(len(pieces))]
		if rng.Intn(4) == 0 {
			ins = ""
		}
		want = want[:start] + ins + want[end:]
		r = r.Replace(start, end, ins)
		if i%100 == 0 || i == 2999 {
			checkRope(t, r, want)
		}
	}
}

func runeBoundary(s string, i int) int {
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

func checkRope(t *testing.T, r Rope, want string) {
	t.Helper()
	if got := r.String(); got != want {
		t.Fatalf("content differs: got %d bytes, want %d", len(got), len(want))
	}
	checkBalanced(t, r.root)
	if r.LenChars() != utf8.RuneCountInString(want) {
		t.Fatalf("LenChars = %d, want %d", r.LenChars(), utf8.RuneCountInString(want))
	}
	if r.LenUTF16() != len(utf16.Encode([]rune(want))) {
		t.Fatalf("LenUTF16 wrong")
	}
	if r.LenLines() != strings.Count(want, "\n")+1 {
		t.Fatalf("LenLines wrong")
	}
	chars, units := 0, 0
	for i, c := range want {
		if r.ByteToChar(i) != chars || r.CharToByte(chars) != i {
			t.Fatalf("char conversion wrong at byte %d", i)
		}
		if r.ByteToUTF16(i) != units || r.UTF16ToByte(units) != i {
			t.Fatalf("utf16 conversion wrong at byte %d", i)
		}
		if got, n := r.RuneAt(i); got != c || n != utf8.RuneLen(c) {
			t.Fatalf("RuneAt(%d) = %q", i, got)
		}
		if got, _ := r.RuneBefore(i + utf8.RuneLen(c)); got != c {
			t.Fatalf("RuneBefore(%d) = %q", i+utf8.RuneLen(c), got)
		}
		chars++
		units += utf16Len(c)
	}
	pos := 0
	for line, content := range strings.Split(want, "\n") {
		if r.LineStart(line) != pos {
			t.Fatalf("LineStart(%d) = %d, want %d", line, r.LineStart(line), pos)
		}
		if r.ByteToLine(pos) != line {
			t.Fatalf("ByteToLine(%d) = %d, want %d", pos, r.ByteToLine(pos), line)
		}
		pos += len(content) + 1
	}
}

func checkBalanced(t *testing.T, n *node) {
	t.Helper()
	if n == nil || n.isLeaf() {
		return
	}
	if d := n.left.height - n.right.height; d < -1 || d > 1 {
		t.Fatalf("unbalanced node: heights %d and %d", n.left.height, n.right.height)
	}
	checkBalanced(t, n.left)
	checkBalanced(t, n.right)
}

func TestRopeKeepsOldVersions(t *testing.T) {
	a := NewRope(strings.Repeat("line\n", 1000))
	b := a.Replace(10, 20, "changed")
	if a.String() != strings.Repeat("line\n", 1000) {
		t.Fatal("editing changed the original rope")
	}
	if !strings.Contains(b.String(), "changed") {
		t.Fatal("edit missing")
	}
}

func BenchmarkRopeEditLargeFile(b *testing.B) {
	r := NewRope(strings.Repeat("\tconst value = someFunction(argument, 42)\n", 100000))
	mid := r.LineStart(50000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r = r.Insert(mid, "x")
		r = r.Delete(mid, mid+1)
	}
}
