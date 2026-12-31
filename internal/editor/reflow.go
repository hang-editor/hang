package editor

import (
	"math"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/hang-editor/hang/internal/text"
)

// DefaultTextWidth is the width :reflow wraps at without an argument, as
// Helix's text-width.
const DefaultTextWidth = 80

// ReflowSelections hard-wraps each selection's text at width, as Helix's
// :reflow.
func (e *Editor) ReflowSelections(width int) {
	edits := make([]text.Edit, 0, e.sel.Len())
	for _, r := range e.sel.Ranges {
		edits = append(edits, text.Edit{From: r.From(), To: r.To(), Text: Reflow(r.Fragment(e.text), width)})
	}
	e.Apply(text.NewChangeSet(e.text.Len(), edits), nil)
	e.Commit()
}

// Reflow is Helix's reflow_hard_wrap: textwrap 0.16's refill with ASCII
// space word separation, no hyphenation, broken long words and the
// optimal-fit algorithm. The prefix of the first line (spaces and
// - + * > # /) starts the text, the prefix the other lines share starts
// the following lines.
func Reflow(s string, width int) string {
	unfilled, initial, subsequent, ending := unfill(s)
	stripped, had := strings.CutSuffix(unfilled, ending)
	out := fill(stripped, width, initial, subsequent, ending)
	if had {
		out += ending
	}
	return out
}

func displayWidth(s string) int { return uniseg.StringWidth(s) }

func isPrefixChar(r rune) bool { return strings.ContainsRune(" -+*>#/", r) }

func unfill(s string) (unfilled, initial, subsequent, ending string) {
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1] // as Rust's lines()
	}
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		prefix := line[:len(line)-len(strings.TrimLeftFunc(line, isPrefixChar))]
		switch {
		case i == 0:
			initial = prefix
		case i == 1:
			subsequent = prefix
		default:
			for j := 0; j < len(prefix) && j < len(subsequent); j++ {
				if prefix[j] != subsequent[j] {
					subsequent = prefix[:j]
					break
				}
			}
			if len(prefix) < len(subsequent) {
				subsequent = prefix
			}
		}
	}
	var b strings.Builder
	detected := ""
	rest := s
	idx := 0
	for {
		lf := strings.IndexByte(rest, '\n')
		var line, end string
		if lf < 0 {
			if rest == "" {
				break
			}
			line, rest = rest, ""
		} else {
			if lf == 0 || (lf == 1 && rest[0] == '\r') {
				rest = rest[lf+1:]
				continue
			}
			line, end = rest[:lf], "\n"
			if rest[lf-1] == '\r' {
				line, end = rest[:lf-1], "\r\n"
			}
			rest = rest[lf+1:]
		}
		if idx == 0 {
			b.WriteString(line[min(len(initial), len(line)):])
		} else {
			b.WriteByte(' ')
			b.WriteString(line[min(len(subsequent), len(line)):])
		}
		if end != "" && (detected == "" || detected == "\r\n" && end == "\n") {
			detected = end
		}
		idx++
		if lf < 0 {
			break
		}
	}
	if detected != "" && strings.HasSuffix(s, detected) {
		b.WriteString(detected)
	}
	if detected == "" {
		detected = "\n"
	}
	return b.String(), initial, subsequent, detected
}

func fill(s string, width int, initial, subsequent, ending string) string {
	if len(s) < width && !strings.Contains(s, "\n") && initial == "" {
		return strings.TrimRight(s, " ")
	}
	var lines []string
	for _, line := range strings.Split(s, ending) {
		lines = wrapLine(line, width, initial, subsequent, lines)
	}
	return strings.Join(lines, ending)
}

type twWord struct {
	word, whitespace string
	width            int
}

func findWords(line string) []twWord {
	var words []twWord
	start, inSpace := 0, false
	add := func(s string) {
		w := strings.TrimRight(s, " ")
		words = append(words, twWord{w, s[len(w):], displayWidth(w)})
	}
	for i, c := range line {
		if inSpace && c != ' ' {
			add(line[start:i])
			start = i
		}
		inSpace = c == ' '
	}
	if start < len(line) {
		add(line[start:])
	}
	return words
}

func breakApart(w twWord, lineWidth int) []twWord {
	var out []twWord
	offset, width := 0, 0
	for i, c := range w.word {
		cw := uniseg.StringWidth(string(c))
		if width > 0 && width+cw > lineWidth {
			out = append(out, twWord{w.word[offset:i], "", width})
			offset, width = i, cw
			continue
		}
		width += cw
	}
	if offset < len(w.word) {
		out = append(out, twWord{w.word[offset:], w.whitespace, width})
	}
	return out
}

func wrapLine(line string, width int, initial, subsequent string, lines []string) []string {
	indent := subsequent
	if len(lines) == 0 {
		indent = initial
	}
	if len(line) < width && indent == "" {
		return append(lines, strings.TrimRight(line, " "))
	}
	widths := []int{max(width-displayWidth(initial), 0), max(width-displayWidth(subsequent), 0)}
	var words []twWord
	for _, w := range findWords(line) {
		if w.width > widths[1] {
			words = append(words, breakApart(w, widths[1])...)
		} else {
			words = append(words, w)
		}
	}
	if initial != "" {
		words = append([]twWord{{}}, words...)
	}
	idx := 0
	for _, ws := range optimalFit(words, widths) {
		if len(ws) == 0 {
			lines = append(lines, "")
			continue
		}
		last := ws[len(ws)-1]
		n := -len(last.whitespace)
		for _, w := range ws {
			n += len(w.word) + len(w.whitespace)
		}
		prefix := ""
		if len(lines) == 0 {
			prefix = initial
		} else {
			prefix = subsequent
		}
		lines = append(lines, prefix+line[idx:idx+n])
		idx += n + len(last.whitespace)
	}
	return lines
}

// optimalFit is textwrap's wrap_optimal_fit with its default penalties,
// as a plain dynamic program.
func optimalFit(words []twWord, lineWidths []int) [][]twWord {
	const (
		nlinePenalty          = 1000.0
		overflowPenalty       = 50.0 * 50.0
		shortLastLineFraction = 4.0
		shortLastLinePenalty  = 25.0
	)
	n := len(words)
	if n == 0 {
		return [][]twWord{nil}
	}
	widths := make([]float64, n+1)
	space := 0.0 // the widest whitespace after a word
	for i, w := range words {
		ws := float64(displayWidth(w.whitespace))
		widths[i+1] = widths[i] + float64(w.width) + ws
		space = math.Max(space, ws)
	}
	defaultWidth := float64(lineWidths[len(lineWidths)-1])
	widest := 1.0 // the largest target, to stop looking back
	for _, w := range lineWidths {
		widest = math.Max(widest, float64(w))
	}
	cost := make([]float64, n+1)
	prev := make([]int, n+1)
	lineNo := make([]int, n+1)
	for j := 1; j <= n; j++ {
		cost[j] = math.Inf(1)
		trailing := float64(displayWidth(words[j-1].whitespace))
		// Lines starting further back are wider. A line costs at least
		// nlinePenalty*(its width+space)/(widest+space), overflowing or
		// not, so cost[i] is at least least(i). Once a line from i
		// overflows by more than the best cost so far allows on top of
		// least(i), starting it earlier only costs more, its overflow
		// growing faster than least shrinks. So the search looks back
		// over the words of about a line, not over the paragraph.
		least := func(i int) float64 { return nlinePenalty * widths[i] / (widest + space) }
		for i := j - 1; i >= 0; i-- {
			width := widths[j] - widths[i] - trailing
			if width > widest && least(i)+nlinePenalty+(width-widest)*overflowPenalty > cost[j] {
				break
			}
			lw := defaultWidth
			if lineNo[i] < len(lineWidths) {
				lw = float64(lineWidths[lineNo[i]])
			}
			target := math.Max(lw, 1)
			c := cost[i] + nlinePenalty
			switch {
			case width > target:
				c += (width - target) * overflowPenalty
			case j < n:
				gap := target - width
				c += gap * gap
			case i+1 == j && width < target/shortLastLineFraction:
				c += shortLastLinePenalty
			}
			if c <= cost[j] { // the earliest start wins a tie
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
