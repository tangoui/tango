package flexbox

import "github.com/tangoui/tango/ui/geom"

// SolveIncremental lays out a root with a definite size, preserving clean
// subtrees. Use SetStyle, SetChildren and MarkDirty to record input changes.
func SolveIncremental(root *Node, w, h float32) (rootArranged bool) {
	if !root.arranged {
		Solve(root, w, h)
		return true
	}
	settle(root)
	root.Rect = geom.Rect{W: w, H: h}
	rootArranged = root.dirtySelf || !sameSize(root.lastSize, geom.Size{W: w, H: h})
	incrementalPass.arrange(root, w, h)
	return rootArranged
}

// SolveAtIncremental is the incremental counterpart to SolveAt.
func SolveAtIncremental(root *Node, w, h float32, fw, fh bool) geom.Size {
	if !root.arranged {
		return SolveAt(root, w, h, fw, fh)
	}
	settle(root)
	sz := incrementalPass.measure(root, w, h, fw, fh)
	root.Rect.W, root.Rect.H = sz.W, sz.H
	incrementalPass.arrange(root, sz.W, sz.H)
	return sz
}

// settle visits only marked paths, deepest first. A parent needs new
// measurements if any of its children's previous results could differ.
func settle(n *Node) bool {
	for child := n.dirtyChild; child != nil; child = child.dirtyNext {
		if settle(child) {
			n.dirtySelf = true
		}
	}
	if !n.dirtySelf {
		return false
	}
	if n.memoOverflow {
		// Some constraints that an ancestor may depend on were evicted.
		n.nmemo = 0
		n.memoOverflow = false
		return true
	}
	changed := !n.arranged
	for i := 0; i < int(n.nmemo); i++ {
		m := n.memoAt(i)
		out := incrementalPass.measureUncached(n, m.cw, m.ch, m.fw, m.fh)
		changed = changed || !sameSize(out, m.out)
		m.out = out
	}
	return changed
}

// A detached subtree has no prior parent constraints. Discard its layout
// state so it can be safely used again, including under another parent.
func (n *Node) invalidateSubtree() {
	gen := n.gen
	n.arranged = false
	n.gen = 0
	n.nmemo = 0
	n.memoOverflow = false
	n.dirtySelf, n.dirtyDesc = false, false
	n.dirtyChild, n.dirtyNext = nil, nil
	for _, child := range n.Children {
		// A full solve can leave a detached node's old Children slice
		// pointing at nodes that have since moved to another parent.
		// Their layout state and dirty links belong to the current tree.
		if child.parent != n || child.parentGen != gen {
			continue
		}
		child.parentGen = 0
		child.invalidateSubtree()
	}
}

// MeasuredSizeChanged compares a leaf's current measurement against its
// cached constraints. Unknown or evicted constraints require a solve.
func (n *Node) MeasuredSizeChanged() bool {
	if !n.arranged || n.dirtySelf || n.memoOverflow || n.ScrollX || n.ScrollY || len(n.Children) != 0 {
		return true
	}
	for i := 0; i < int(n.nmemo); i++ {
		m := n.memoAt(i)
		if !sameSize(incrementalPass.measureUncached(n, m.cw, m.ch, m.fw, m.fh), m.out) {
			return true
		}
	}
	return false
}
