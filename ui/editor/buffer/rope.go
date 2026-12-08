package buffer

import (
	"strings"
	"unicode/utf8"
)

// Leaf size policy. Leaves are built at about leafTarget bytes, never exceed
// leafMax, and edits keep them at least leafMin bytes (except when the whole
// document is smaller) so the tree does not fragment over long sessions.
const (
	leafTarget = 1024
	leafMax    = 2048
	leafMin    = 512
	leafGrow   = leafTarget + leafMin/4
)

// node is one node of a persistent, height-balanced (AVL) binary rope.
// Nodes are never mutated after construction, so subtrees are shared freely
// between snapshots and may be read from any goroutine.
//
// A leaf has no children and holds a non-empty chunk of text that starts on a
// rune boundary. Internal nodes always have two children and cache the total
// byte and newline counts of their subtree.
type node struct {
	left, right *node
	text        string // leaf only
	bytes       int    // total bytes in subtree
	lines       int    // number of '\n' in subtree
	height      int32  // 0 for leaves
	pathChild   uint8  // identifies the child allocated together with this node
}

const (
	leftInPath uint8 = iota + 1
	rightInPath
)

func (n *node) isLeaf() bool { return n.left == nil }

// A child in the same allocation is borrowed while traversing. Detach it
// when sharing it independently, so it cannot keep its previous ancestors
// and their other subtrees alive.
func (n *node) leftTree() *node {
	if n.pathChild == leftInPath {
		return detach(n.left)
	}
	return n.left
}

func (n *node) rightTree() *node {
	if n.pathChild == rightInPath {
		return detach(n.right)
	}
	return n.right
}

func (n *node) allocatedChild() *node {
	switch n.pathChild {
	case leftInPath:
		return n.left
	case rightInPath:
		return n.right
	default:
		return nil
	}
}

// detach copies the remaining part of the allocation's path. The untouched
// subtrees already have independent allocations and stay shared.
func detach(n *node) *node {
	if n.pathChild == 0 {
		return new(*n)
	}
	size := 1
	for child := n.allocatedChild(); child != nil; child = child.allocatedChild() {
		size++
	}
	path := make([]node, size)
	for i := 0; i < size-1; i++ {
		path[i] = *n
		if n.pathChild == leftInPath {
			path[i].left = &path[i+1]
		} else {
			path[i].right = &path[i+1]
		}
		n = n.allocatedChild()
	}
	path[size-1] = *n
	return &path[0]
}

func newLeaf(text string) *node {
	return &node{text: text, bytes: len(text), lines: strings.Count(text, "\n")}
}

func concat2(l, r *node) *node {
	return new(branch(l, r))
}

func branch(l, r *node) node {
	return node{
		left: l, right: r,
		bytes:  l.bytes + r.bytes,
		lines:  l.lines + r.lines,
		height: max(l.height, r.height) + 1,
	}
}

// balance builds a node from l and r whose heights differ by at most 2,
// rotating as needed to restore the AVL property.
func balance(l, r *node) *node {
	switch {
	case l.height > r.height+1:
		if l.left.height >= l.right.height {
			return concat2(l.leftTree(), concat2(l.rightTree(), r))
		}
		lr := l.right
		return concat2(concat2(l.leftTree(), lr.leftTree()), concat2(lr.rightTree(), r))
	case r.height > l.height+1:
		if r.right.height >= r.left.height {
			return concat2(concat2(l, r.leftTree()), r.rightTree())
		}
		rl := r.left
		return concat2(concat2(l, rl.leftTree()), concat2(rl.rightTree(), r.rightTree()))
	}
	return concat2(l, r)
}

// join concatenates two ropes (either may be nil) in O(|h(l) - h(r)|).
func join(l, r *node) *node {
	if l == nil {
		return r
	}
	if r == nil {
		return l
	}
	switch {
	case l.height > r.height+1:
		return balance(l.leftTree(), join(l.rightTree(), r))
	case r.height > l.height+1:
		return balance(join(l, r.leftTree()), r.rightTree())
	}
	return concat2(l, r)
}

// prefix returns the leaves lying wholly before off. off must be a leaf
// boundary. Cost is O(log n) because join costs telescope along the path.
func prefix(n *node, off int) *node {
	if n == nil || off <= 0 {
		return nil
	}
	if off >= n.bytes {
		return n
	}
	if off < n.left.bytes {
		return prefix(n.left, off)
	}
	if off == n.left.bytes {
		return n.leftTree()
	}
	return join(n.leftTree(), prefix(n.right, off-n.left.bytes))
}

// suffix returns the leaves lying wholly at or after off. off must be a leaf
// boundary.
func suffix(n *node, off int) *node {
	if n == nil || off >= n.bytes {
		return nil
	}
	if off <= 0 {
		return n
	}
	if off > n.left.bytes {
		return suffix(n.right, off-n.left.bytes)
	}
	if off == n.left.bytes {
		return n.rightTree()
	}
	return join(suffix(n.left, off), n.rightTree())
}

// leafAt returns the leaf containing byte off and the leaf's start offset.
// For off == n.bytes it returns the last leaf.
func leafAt(n *node, off int) (*node, int) {
	start := 0
	for !n.isLeaf() {
		if off < n.left.bytes {
			n = n.left
		} else {
			off -= n.left.bytes
			start += n.left.bytes
			n = n.right
		}
	}
	return n, start
}

// chunkBounds returns the end offsets of the pieces text should be split into
// so that each piece is at most leafMax bytes and roughly leafTarget bytes
// long. Cuts are moved forward to rune boundaries.
func chunkBounds(text string) []int {
	n := len(text)
	if n == 0 {
		return nil
	}
	if n <= leafMax {
		return []int{n}
	}
	k := (n + leafTarget - 1) / leafTarget
	ends := make([]int, 0, k)
	prev := 0
	for i := 1; i < k; i++ {
		cut := n * i / k
		// Advance to the next rune start (at most utf8.UTFMax-1 bytes).
		for j := 0; j < utf8.UTFMax-1 && cut < n && !utf8.RuneStart(text[cut]); j++ {
			cut++
		}
		if cut > prev && cut < n {
			ends = append(ends, cut)
			prev = cut
		}
	}
	return append(ends, n)
}

// build returns a balanced rope holding text, split into leaves of about
// leafTarget bytes. Nodes are slab-allocated to keep loading 100 MB cheap.
func build(text string) *node {
	if text == "" {
		return nil
	}
	if len(text) <= leafMax {
		return newLeaf(text)
	}
	ends := chunkBounds(text)
	leaves := make([]node, len(ends))
	ptrs := make([]*node, len(ends))
	start := 0
	for i, end := range ends {
		t := text[start:end]
		leaves[i] = node{text: t, bytes: len(t), lines: strings.Count(t, "\n")}
		ptrs[i] = &leaves[i]
		start = end
	}
	inner := make([]node, 0, len(ptrs)-1)
	var rec func(p []*node) *node
	rec = func(p []*node) *node {
		if len(p) == 1 {
			return p[0]
		}
		mid := len(p) / 2
		l, r := rec(p[:mid]), rec(p[mid:])
		inner = append(inner, node{
			left: l, right: r,
			bytes:  l.bytes + r.bytes,
			lines:  l.lines + r.lines,
			height: max(l.height, r.height) + 1,
		})
		return &inner[len(inner)-1]
	}
	return rec(ptrs)
}

// replace returns a rope equal to n with bytes [start, end) replaced by text.
// Only the leaves touching the edit are rewritten; the rest is shared.
func replace(n *node, start, end int, text string) *node {
	if n == nil {
		return build(text)
	}
	l1, lo := leafAt(n, start)
	l2, a2 := leafAt(n, end)
	hi := a2 + l2.bytes
	content := l1.text[:start-lo] + text + l2.text[end-a2:]
	if l1 == l2 && growsLeaf(l1.bytes, len(content), len(text)) {
		cut := len(content) / 2
		for j := 0; j < utf8.UTFMax-1 && !utf8.RuneStart(content[cut]); j++ {
			cut++
		}
		middle := concat2(newLeaf(content[:cut]), newLeaf(content[cut:]))
		return splice(n, lo, hi, middle)
	}
	if l1 == l2 && len(content) >= leafMin && len(content) <= leafMax {
		return replaceLeaf(n, start, newLeaf(content))
	}

	// Absorb a neighbour so no undersized leaf is left behind.
	if len(content) < leafMin {
		if lo > 0 {
			prev, pstart := leafAt(n, lo-1)
			content = prev.text + content
			lo = pstart
		} else if hi < n.bytes {
			next, _ := leafAt(n, hi)
			content += next.text
			hi += next.bytes
		}
	}
	return splice(n, lo, hi, build(content))
}

// Split a growing leaf before repeated short edits have to copy leafMax bytes.
func growsLeaf(oldSize, size, inserted int) bool {
	return size > leafGrow && size > oldSize && inserted <= utf8.UTFMax
}

// replaceEdits applies a validated batch back to front. Consecutive edits
// within one leaf can share a single text and path copy.
func replaceEdits(root *node, edits []Edit) *node {
	for end := len(edits); end > 0; {
		e := edits[end-1]
		if e.Start == e.End && e.Text == "" {
			end--
			continue
		}
		first := end - 1
		if end > 1 && root != nil {
			leaf, lo := leafAt(root, e.Start)
			hi := lo + leaf.bytes
			if e.End < hi || hi == root.bytes {
				for first > 0 && edits[first-1].Start >= lo {
					first--
				}
				if end-first > 1 {
					if next := editLeafBatch(leaf, lo, edits[first:end]); next != nil {
						root = replaceLeaf(root, e.Start, next)
						end = first
						continue
					}
				}
			}
		}
		// If a group does not fit, use the general path for the entire
		// group without scanning the remaining edits in it again.
		for end > first {
			end--
			e := edits[end]
			if e.Start != e.End || e.Text != "" {
				root = replace(root, e.Start, e.End, normalizeEOL(e.Text))
			}
		}
	}
	return root
}

func editLeafBatch(leaf *node, lo int, edits []Edit) *node {
	size := leaf.bytes
	for _, e := range edits {
		size += len(e.Text) - strings.Count(e.Text, "\r\n") - (e.End - e.Start)
	}
	if size < leafMin || size > leafMax {
		return nil
	}
	var out strings.Builder
	out.Grow(size)
	from := 0
	for _, e := range edits {
		out.WriteString(leaf.text[from : e.Start-lo])
		if first := strings.IndexByte(e.Text, '\r'); first >= 0 {
			writeNormalizedEOL(&out, e.Text, first)
		} else {
			out.WriteString(e.Text)
		}
		from = e.End - lo
	}
	out.WriteString(leaf.text[from:])
	return newLeaf(out.String())
}

// A multi-edit batch publishes only its final root. Copy the nodes for each
// edit independently so the next edit can share them without detaching a path.
func replaceLeaf(n *node, off int, leaf *node) *node {
	if n.isLeaf() {
		return leaf
	}
	if off < n.left.bytes {
		return concat2(replaceLeaf(n.left, off, leaf), n.rightTree())
	}
	return concat2(n.leftTree(), replaceLeaf(n.right, off-n.left.bytes, leaf))
}

// splice replaces a leaf-aligned range, sharing the sibling at each level
// where the range is wholly on one side. Only a range spanning both children
// needs separate prefix and suffix trees.
func splice(n *node, lo, hi int, middle *node) *node {
	if lo == 0 && hi == n.bytes {
		return middle
	}
	leftBytes := n.left.bytes
	switch {
	case hi <= leftBytes:
		return join(splice(n.left, lo, hi, middle), n.rightTree())
	case lo >= leftBytes:
		return join(n.leftTree(), splice(n.right, lo-leftBytes, hi-leftBytes, middle))
	default:
		return join(join(prefix(n, lo), middle), suffix(n, hi))
	}
}

// localChild selects the subtree containing both edit boundaries. An end on
// a boundary belongs to the following leaf.
func (n *node) localChild(start, end int) (child *node, startInChild, endInChild int, side uint8) {
	leftBytes := n.left.bytes
	if start >= leftBytes {
		return n.right, start - leftBytes, end - leftBytes, rightInPath
	}
	if end < leftBytes {
		return n.left, start, end, leftInPath
	}
	return nil, 0, 0, 0
}

func (n *node) withChild(side uint8, child *node) node {
	if side == leftInPath {
		return branch(child, n.rightTree())
	}
	return branch(n.leftTree(), child)
}

// replaceLocal descends once, then allocates the path together if the edit
// fits a single leaf. Only the parent may reference an interior node.
func replaceLocal(n, editedLeaf *node, start, end int, text string) (*node, *node) {
	type branchEdit struct {
		old  *node
		side uint8
	}
	var shortPath [20]branchEdit
	path := shortPath[:0]
	for !n.isLeaf() {
		child, lo, hi, side := n.localChild(start, end)
		if child == nil {
			return nil, nil
		}
		path = append(path, branchEdit{n, side})
		n, start, end = child, lo, hi
	}
	leaf := editLeaf(n, start, end, text)
	if leaf.bytes == 0 {
		return nil, nil
	}
	if len(path) == 0 {
		updated := new(leaf)
		return updated, updated
	}
	// Moving to another leaf often requires detaching the previous path.
	// Keep each new branch independent so another move can share it cheaply.
	if editedLeaf != nil && editedLeaf != n {
		updated := new(leaf)
		root := updated
		for i := len(path) - 1; i >= 0; i-- {
			root = new(path[i].old.withChild(path[i].side, root))
		}
		return root, updated
	}
	nodes := make([]node, len(path)+1)
	nodes[len(path)] = leaf
	byteDelta, lineDelta := leaf.bytes-n.bytes, leaf.lines-n.lines
	for i, p := range path {
		updated := node{
			bytes:     p.old.bytes + byteDelta,
			lines:     p.old.lines + lineDelta,
			height:    p.old.height,
			pathChild: p.side,
		}
		if p.side == leftInPath {
			updated.left, updated.right = &nodes[i+1], p.old.rightTree()
		} else {
			updated.left, updated.right = p.old.leftTree(), &nodes[i+1]
		}
		nodes[i] = updated
	}
	return &nodes[0], &nodes[len(path)]
}

func editLeaf(n *node, start, end int, text string) node {
	size := n.bytes - (end - start) + len(text)
	if size < leafMin || size > leafMax || growsLeaf(n.bytes, size, len(text)) {
		return node{}
	}
	// A continuation byte may be valid by itself or belong to a rune. Let
	// the general validator inspect the surrounding bytes in either case.
	if (start < n.bytes && !utf8.RuneStart(n.text[start])) ||
		(end != start && end < n.bytes && !utf8.RuneStart(n.text[end])) {
		return node{}
	}
	removed := n.text[start:end]
	content := n.text[:start] + text + n.text[end:]
	lines := n.lines - strings.Count(removed, "\n") + strings.Count(text, "\n")
	return node{text: content, bytes: size, lines: lines}
}

// newlinesBefore returns the number of '\n' bytes in [0, off).
func newlinesBefore(n *node, off int) int {
	lines := 0
	for !n.isLeaf() {
		if off < n.left.bytes {
			n = n.left
		} else {
			off -= n.left.bytes
			lines += n.left.lines
			n = n.right
		}
	}
	return lines + strings.Count(n.text[:off], "\n")
}

// afterNewline returns the offset just past the k-th '\n' (k >= 1).
func afterNewline(n *node, k int) int {
	off := 0
	for !n.isLeaf() {
		if k <= n.left.lines {
			n = n.left
		} else {
			k -= n.left.lines
			off += n.left.bytes
			n = n.right
		}
	}
	// Counting halves is worthwhile only for later queries in leaves whose
	// lines are short on average (about 32 bytes or less): there the byte
	// search would pay one call per short preceding line. A leaf with a few
	// newlines bunched at its start but long lines elsewhere keeps the
	// original byte search, which then stops after a few short calls.
	if k > 8 && n.lines >= 32 && n.bytes <= n.lines*32 {
		return off + leafAfterNewline(n.text, k)
	}
	t := n.text
	for {
		i := strings.IndexByte(t, '\n')
		k--
		if k == 0 {
			return off + i + 1
		}
		off += i + 1
		t = t[i+1:]
	}
}

// leafAfterNewline selects the k-th newline in text (1 <= k <= its newline
// count) and returns the byte just after it. Sparse/early queries use the
// simple byte search. For a later newline, count and skip halves first:
// this avoids one IndexByte call per preceding short line, without storing
// an index or changing a leaf's immutable representation. Splitting text
// at a byte inside UTF-8 is safe here: only ASCII '\n' bytes are counted.
func leafAfterNewline(text string, k int) int {
	off := 0
	for k > 8 && len(text) > 64 {
		mid := len(text) / 2
		left := strings.Count(text[:mid], "\n")
		if k <= left {
			text = text[:mid]
		} else {
			k -= left
			off += mid
			text = text[mid:]
		}
	}
	for {
		i := strings.IndexByte(text, '\n')
		k--
		if k == 0 {
			return off + i + 1
		}
		off += i + 1
		text = text[i+1:]
	}
}

// lineAt returns line i (without its newline). i must be in range. Most
// editor lines fit in a leaf: locate their start once, then find their end
// directly in that leaf instead of walking from the root and rescanning
// the same newlines for LineStart, lineEnd and slice separately.
func lineAt(n *node, i int) string {
	root, line := n, i
	off := 0
	for !n.isLeaf() {
		if i <= n.left.lines {
			n = n.left
		} else {
			i -= n.left.lines
			off += n.left.bytes
			n = n.right
		}
	}
	start := 0
	if i > 0 {
		start = afterNewline(n, i)
	}
	if i < n.lines {
		// The ending newline is in this leaf. Otherwise skip the scan:
		// very long lines may occupy several newline-free leaves.
		tail := n.text[start:]
		end := strings.IndexByte(tail, '\n')
		return tail[:end]
	}
	// A cross-leaf line still needs a copy; use the existing range reader.
	end := root.bytes
	if line < root.lines {
		end = afterNewline(root, line+1) - 1
	}
	return slice(root, off+start, end)
}

// slice returns bytes [start, end) of n. Ranges inside one leaf are returned
// without copying.
func slice(n *node, start, end int) string {
	if start >= end {
		return ""
	}
	for !n.isLeaf() {
		switch {
		case end <= n.left.bytes:
			n = n.left
		case start >= n.left.bytes:
			start -= n.left.bytes
			end -= n.left.bytes
			n = n.right
		default:
			var b strings.Builder
			b.Grow(end - start)
			appendRange(&b, n, start, end, "")
			return b.String()
		}
	}
	return n.text[start:end]
}

// appendRange writes bytes [start, end) of n to b. When eol is non-empty each
// '\n' is written as eol instead.
func appendRange(b *strings.Builder, n *node, start, end int, eol string) {
	if start >= end {
		return
	}
	if n.isLeaf() {
		t := n.text[start:end]
		if eol == "" {
			b.WriteString(t)
			return
		}
		for {
			i := strings.IndexByte(t, '\n')
			if i < 0 {
				b.WriteString(t)
				return
			}
			b.WriteString(t[:i])
			b.WriteString(eol)
			t = t[i+1:]
		}
	}
	lb := n.left.bytes
	if start < lb {
		appendRange(b, n.left, start, min(end, lb), eol)
	}
	if end > lb {
		appendRange(b, n.right, max(start-lb, 0), end-lb, eol)
	}
}
