package flexbox

import "slices"

// Parent returns the node's parent as established by SetChildren.
func (n *Node) Parent() *Node { return n.parent }

// SetChildren installs an identity-ordered list of children. Callers moving
// nodes between parents must remove them from their old list first.
func (n *Node) SetChildren(kids []*Node) {
	if slices.Equal(n.Children, kids) {
		for _, child := range kids {
			child.parent = n
		}
		return
	}
	for _, child := range n.Children {
		if child.parent == n {
			child.parent = nil
		}
	}
	for _, child := range kids {
		child.parent = n
	}
	for _, child := range n.Children {
		if child.parent == nil {
			child.invalidateSubtree()
		}
	}
	n.MarkDirty()
	n.Children = kids
	// Rebuild the dirty-child list when membership changes; the parent is
	// already marked before adjusting descendant flags, so its own link
	// in the ancestor's list remains valid.
	n.dirtyChild = nil
	for _, child := range kids {
		child.dirtyNext = nil
		if child.dirtySelf || child.dirtyDesc {
			child.dirtyNext = n.dirtyChild
			n.dirtyChild = child
		}
	}
	n.dirtyDesc = n.dirtyChild != nil
}

// SetStyle compares layout inputs, including unset (NaN) absolute offsets.
func (n *Node) SetStyle(s Style) {
	old := n.Style
	n.Style = s
	if parentStyleChanged(old, s) && n.parent != nil {
		n.parent.MarkDirty()
	}
	// These fields affect positioning by the parent only.
	old.Margin, old.Grow, old.Shrink = s.Margin, s.Grow, s.Shrink
	old.Basis, old.HasBasis = s.Basis, s.HasBasis
	old.AlignSelf, old.NoStretch = s.AlignSelf, s.NoStretch
	old.Absolute, old.NoMirror = s.Absolute, s.NoMirror
	old.Pos, s.Pos = Pos{}, Pos{}
	if old != s {
		n.MarkDirty()
	}
}

// parentStyleChanged lists inputs read directly by flex/stack (alignment,
// basis, margins, explicit dimensions), resolveFlexible (grow, shrink,
// min/max), placeAbsolute (offsets) and mirror (NoMirror).
func parentStyleChanged(a, b Style) bool {
	return a.Margin != b.Margin || a.Grow != b.Grow || a.Shrink != b.Shrink ||
		a.Basis != b.Basis || a.HasBasis != b.HasBasis ||
		a.AlignSelf != b.AlignSelf || a.NoStretch != b.NoStretch ||
		a.Absolute != b.Absolute || a.NoMirror != b.NoMirror ||
		!sameOffset(a.Pos.Left, b.Pos.Left) || !sameOffset(a.Pos.Top, b.Pos.Top) ||
		!sameOffset(a.Pos.Right, b.Pos.Right) || !sameOffset(a.Pos.Bottom, b.Pos.Bottom) ||
		a.Width != b.Width || a.Height != b.Height ||
		a.MinW != b.MinW || a.MaxW != b.MaxW || a.MinH != b.MinH || a.MaxH != b.MaxH
}

func sameOffset(a, b float32) bool { return a == b || (!set(a) && !set(b)) }

// Dirty reports changes to the node and to its descendants.
func (n *Node) Dirty() (self, desc bool) { return n.dirtySelf, n.dirtyDesc }

// MarkDirty invalidates the node's layout after a measurement input changes.
func (n *Node) MarkDirty() { n.markDirty() }

// markDirty returns the number of ancestor visits for propagation tests.
func (n *Node) markDirty() int {
	if n.dirtySelf {
		return 0
	}
	n.dirtySelf = true
	if n.dirtyDesc {
		// Already linked into its parent's dirty-child list.
		return 0
	}
	visits := 0
	child := n
	for p := n.parent; p != nil; p = p.parent {
		visits++
		alreadyDirty := p.dirtySelf || p.dirtyDesc
		child.dirtyNext = p.dirtyChild
		p.dirtyChild = child
		p.dirtyDesc = true
		if alreadyDirty {
			break
		}
		child = p
	}
	return visits
}
