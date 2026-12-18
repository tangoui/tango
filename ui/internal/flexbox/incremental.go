package flexbox

import "github.com/tangoui/tango/ui/geom"

// SolveIncremental lays out a root with a definite size, preserving clean
// subtrees. Use SetStyle, SetChildren and MarkDirty to record input changes.
func SolveIncremental(root *Node, w, h float32) {
	if !root.arranged {
		Solve(root, w, h)
		return
	}
	settle(root)
	root.Rect = geom.Rect{W: w, H: h}
	incrementalPass.arrange(root, w, h)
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

// settle invalidates measurement results from the changed nodes to the root
// before any new measurements are made.
func settle(n *Node) {
	if n.dirtyDesc {
		for _, child := range n.Children {
			if child.dirtySelf || child.dirtyDesc {
				settle(child)
				n.dirtySelf = true
			}
		}
	}
	if n.dirtySelf {
		n.nmemo = 0
		n.memoOverflow = false
	}
}

// A detached subtree has no prior parent constraints. Discard its layout
// state so it can be safely used again, including under another parent.
func (n *Node) invalidateSubtree() {
	n.arranged = false
	n.gen = 0
	n.nmemo = 0
	n.memoOverflow = false
	n.dirtySelf, n.dirtyDesc = false, false
	for _, child := range n.Children {
		child.invalidateSubtree()
	}
}
