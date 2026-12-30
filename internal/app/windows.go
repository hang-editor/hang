package app

import (
	"strings"

	"github.com/hang-editor/hang/internal/editor"
)

// window shows a buffer. Its id names its view in the buffer's editor, so
// each window keeps its own selection.
type window struct {
	id        int
	b         *buffer
	top, left int // first visible line and column
	// topRow is the first visible row of the top line, with soft wrap.
	topRow int
	// scrolls are top and left of the other buffers the window showed.
	scrolls map[*buffer][2]int
	// jumps is the window's jump list, across the buffers it shows.
	jumps *editor.JumpList
	// accessed are the buffers the window showed before, the last one last
	// (g a); modified the two it edited last, the latest first (g m).
	accessed []*buffer
	modified [2]*buffer

	// The screen area, status line included, set by layout.
	x, y, w, h int
}

// node is a part of the screen: a window, or splits side by side
// (vertical) or stacked.
type node struct {
	win      *window
	vertical bool
	children []*node
	parent   *node
	// size weighs the node against its siblings: the cells it had when
	// resized last, 0 for an even share. Siblings keep their proportions
	// when the terminal resizes.
	size int
}

// newWindow returns a window on b with a fresh id.
func (m *Model) newWindow(b *buffer) *window {
	w := &window{id: m.nextWin, b: b, jumps: &editor.JumpList{}}
	m.nextWin++
	return w
}

// windows returns the windows from the top left to the bottom right.
func (m *Model) windows() []*window {
	var out []*window
	var walk func(n *node)
	walk = func(n *node) {
		if n.win != nil {
			out = append(out, n.win)
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(m.root)
	return out
}

func (m *Model) nodeOf(w *window) *node {
	var found *node
	var walk func(n *node)
	walk = func(n *node) {
		if n.win == w {
			found = n
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(m.root)
	return found
}

// layout gives every window its area: the screen above the bottom row,
// shared equally, with a one-column border between windows side by side.
func (m *Model) layout() {
	var place func(n *node, x, y, w, h int)
	place = func(n *node, x, y, w, h int) {
		if n.win != nil {
			n.win.x, n.win.y, n.win.w, n.win.h = x, y, max(w, 1), max(h, 2)
			return
		}
		k := len(n.children)
		if n.vertical {
			for i, cw := range shares(n.children, w-(k-1), 1) {
				place(n.children[i], x, y, cw, h)
				x += cw + 1
			}
			return
		}
		for i, ch := range shares(n.children, h, 2) {
			place(n.children[i], x, y, w, ch)
			y += ch
		}
	}
	x := 0
	if m.treeShown() {
		x = treeWidth + 1 // the tree and its border
	}
	place(m.root, x, m.top(), m.width-x, max(m.height-1-m.top(), 2))
}

// focus makes w the window keys go to.
func (m *Model) focus(w *window) {
	m.win, m.b = w, w.b
	w.b.ed.SwitchView(w.id)
	w.b.ed.Jumps, w.b.ed.Doc = w.jumps, w.b
	m.scroll()
}

// backToFile focuses the window a panel or the command output was shown
// from, when one of those has the focus and that window is still open:
// commands about the file shown, such as :debug-test, act on that file
// though the pane they opened took the focus.
func (m *Model) backToFile() {
	b := m.b
	if !b.panel && b != m.output || b.panelFrom == nil {
		return
	}
	for _, w := range m.windows() {
		if w == b.panelFrom && w.b != b {
			m.focus(w)
			return
		}
	}
}

// split shows the focused window's buffer in a new window beside it
// (vertical) or below it, and focuses the new one, as Helix does.
func (m *Model) split(vertical bool) {
	old := m.win
	w := m.newWindow(old.b)
	w.top, w.left = old.top, old.left
	n := m.nodeOf(old)
	leaf := &node{win: w}
	if p := n.parent; p != nil && p.vertical == vertical {
		leaf.parent = p
		for i, c := range p.children {
			if c == n {
				p.children = append(p.children[:i+1], append([]*node{leaf}, p.children[i+1:]...)...)
				break
			}
		}
	} else {
		moved := &node{win: n.win, parent: n}
		leaf.parent = n
		n.win, n.vertical, n.children = nil, vertical, []*node{moved, leaf}
	}
	m.layout()
	m.focus(w)
}

// closeWindow closes w; the last window cannot be closed.
func (m *Model) closeWindow(w *window) bool {
	n := m.nodeOf(w)
	p := n.parent
	if p == nil {
		return false
	}
	idx := 0
	for i, c := range p.children {
		if c == n {
			idx = i
			p.children = append(p.children[:i:i], p.children[i+1:]...)
			break
		}
	}
	if len(p.children) == 1 { // a split of one is just its child
		only := p.children[0]
		p.win, p.vertical, p.children = only.win, only.vertical, only.children
		for _, c := range p.children {
			c.parent = p
		}
	}
	w.b.ed.CloseView(w.id)
	if m.win == w {
		next := p
		if next.win == nil {
			next = p.children[max(idx-1, 0)]
		}
		for next.win == nil {
			next = next.children[0]
		}
		m.layout()
		m.focus(next.win)
	}
	m.layout()
	return true
}

// only closes every window but the focused one.
func (m *Model) only() {
	for _, w := range m.windows() {
		if w != m.win {
			w.b.ed.CloseView(w.id)
		}
	}
	m.root = &node{win: m.win}
	m.layout()
	m.scroll()
}

// rotate focuses the next window, wrapping.
func (m *Model) rotate() {
	ws := m.windows()
	for i, w := range ws {
		if w == m.win {
			m.focus(ws[(i+1)%len(ws)])
			return
		}
	}
}

// jump focuses the nearest window in a direction (dx, dy), preferring
// one beside the cursor's row or column.
func (m *Model) jump(dx, dy int) {
	if w := m.neighbour(dx, dy); w != nil {
		m.focus(w)
	}
}

// swap trades places with the nearest window in a direction, keeping the
// focus on the moved window, as Helix's swap_view_*.
func (m *Model) swap(dx, dy int) {
	other := m.neighbour(dx, dy)
	if other == nil {
		return
	}
	a, b := m.nodeOf(m.win), m.nodeOf(other)
	a.win, b.win = b.win, a.win
	m.layout()
	m.focus(m.win)
}

// transpose turns the split holding the focused window from side by side
// to stacked or back, as Helix's transpose_view.
func (m *Model) transpose() {
	if p := m.nodeOf(m.win).parent; p != nil {
		p.vertical = !p.vertical
		m.layout()
		m.scroll()
	}
}

// neighbour is the nearest window in a direction (dx, dy), preferring one
// beside the focused window's middle, or nil.
func (m *Model) neighbour(dx, dy int) *window {
	m.layout()
	cur := m.win
	// The cursor's screen position, to pick among neighbours.
	px, py := cur.x+cur.w/2, cur.y+cur.h/2
	var best *window
	bestDist, bestOff := 0, 0
	for _, w := range m.windows() {
		if w == cur {
			continue
		}
		var dist, off int
		switch {
		case dx < 0 && w.x+w.w <= cur.x:
			dist, off = cur.x-(w.x+w.w), outside(py, w.y, w.y+w.h)
		case dx > 0 && w.x >= cur.x+cur.w:
			dist, off = w.x-(cur.x+cur.w), outside(py, w.y, w.y+w.h)
		case dy < 0 && w.y+w.h <= cur.y:
			dist, off = cur.y-(w.y+w.h), outside(px, w.x, w.x+w.w)
		case dy > 0 && w.y >= cur.y+cur.h:
			dist, off = w.y-(cur.y+cur.h), outside(px, w.x, w.x+w.w)
		default:
			continue
		}
		if best == nil || off < bestOff || (off == bestOff && dist < bestDist) {
			best, bestDist, bestOff = w, dist, off
		}
	}
	return best
}

// outside is how far p lies outside [from, to).
func outside(p, from, to int) int {
	switch {
	case p < from:
		return from - p
	case p >= to:
		return p - to + 1
	}
	return 0
}

// windowCommand runs a window action from the keymap.
func (m *Model) windowCommand(name string, count int) {
	switch name {
	case "grow_view_width", "shrink_view_width", "grow_view_height", "shrink_view_height":
		d := count
		if strings.HasPrefix(name, "shrink") {
			d = -d
		}
		if !m.resize(strings.HasSuffix(name, "width"), d) {
			m.fail("no window beside this one to take the room from")
		}
	case "equalize_views":
		var even func(n *node)
		even = func(n *node) {
			n.size = 0
			for _, c := range n.children {
				even(c)
			}
		}
		even(m.root)
		m.layout()
	case "goto_last_accessed_file":
		w := m.win
		for len(w.accessed) > 0 {
			b := w.accessed[len(w.accessed)-1]
			w.accessed = w.accessed[:len(w.accessed)-1]
			if m.bufferIndex(b) >= 0 && b != w.b {
				m.showOnly(b)
				return
			}
		}
		m.fail("no last accessed buffer")
	case "goto_last_modified_file":
		for _, b := range m.win.modified {
			if b != nil && b != m.win.b && m.bufferIndex(b) >= 0 {
				m.showOnly(b)
				return
			}
		}
		m.fail("no last modified buffer")
	case "vsplit":
		m.split(true)
	case "hsplit":
		m.split(false)
	case "rotate_view":
		m.rotate()
	case "wclose":
		if !m.closeWindow(m.win) {
			m.fail("cannot close the last window")
		}
	case "wonly":
		m.only()
	case "jump_view_left":
		m.jump(-1, 0)
	case "jump_view_right":
		m.jump(1, 0)
	case "jump_view_up":
		m.jump(0, -1)
	case "jump_view_down":
		m.jump(0, 1)
	case "swap_view_left":
		m.swap(-1, 0)
	case "swap_view_right":
		m.swap(1, 0)
	case "swap_view_up":
		m.swap(0, -1)
	case "swap_view_down":
		m.swap(0, 1)
	case "transpose_view":
		m.transpose()
	case "hsplit_new", "vsplit_new":
		m.split(name == "vsplit_new")
		m.show(m.addBuffer("", ""))
	}
}

// shares splits avail cells among siblings by their sizes (an even share
// for those without), each getting at least least when there is room.
func shares(children []*node, avail, least int) []int {
	k := len(children)
	weights := make([]int, k)
	total, unsized, sized := 0, 0, 0
	for i, c := range children {
		weights[i] = c.size
		if c.size > 0 {
			sized += c.size
		} else {
			unsized++
		}
	}
	if unsized > 0 { // those without a size get the average
		even := max(avail/k, 1)
		if sized > 0 && unsized < k {
			even = max(sized/(k-unsized), 1)
		}
		for i := range weights {
			if weights[i] == 0 {
				weights[i] = even
			}
		}
	}
	for _, wt := range weights {
		total += wt
	}
	out := make([]int, k)
	used := 0
	for i := range out {
		if i == k-1 {
			out[i] = avail - used
			break
		}
		out[i] = avail * weights[i] / max(total, 1)
		if avail >= least*k {
			out[i] = max(out[i], least)
		}
		used += out[i]
	}
	if avail >= least*k && out[k-1] < least { // the last one too
		for i := k - 2; i >= 0 && out[k-1] < least; i-- {
			give := min(out[i]-least, least-out[k-1])
			out[i] -= give
			out[k-1] += give
		}
	}
	return out
}

// resize grows the focused window by d columns (wide) or rows, taking
// them from its neighbour in the nearest split of that direction (the
// next one, or the previous for the last). It reports whether there was
// such a split.
func (m *Model) resize(wide bool, d int) bool {
	n := m.nodeOf(m.win)
	for n.parent != nil && n.parent.vertical != wide {
		n = n.parent
	}
	p := n.parent
	if p == nil {
		return false
	}
	at := 0
	for i, c := range p.children {
		if c == n {
			at = i
		}
	}
	other := at + 1
	if other == len(p.children) {
		other = at - 1
	}
	// Every sibling keeps the cells it has now; two of them change.
	least := 2
	if wide {
		least = 1
	}
	for _, c := range p.children {
		c.size = extent(c, wide)
	}
	d = min(d, p.children[other].size-least) // the neighbour keeps its least
	d = max(d, least-n.size)
	n.size += d
	p.children[other].size -= d
	m.layout()
	return true
}

// extent is how many columns (wide) or rows a node takes on screen.
func extent(n *node, wide bool) int {
	from, to := 1<<30, 0
	var walk func(n *node)
	walk = func(n *node) {
		if w := n.win; w != nil {
			if wide {
				from, to = min(from, w.x), max(to, w.x+w.w)
			} else {
				from, to = min(from, w.y), max(to, w.y+w.h)
			}
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(n)
	return max(to-from, 1)
}
