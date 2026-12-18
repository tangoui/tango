package flexbox

import "slices"

// Parent returns the parent linked by SetChildren or the last full solve.
// A full solve can remove a child by direct assignment to Children. Its
// old link becomes invalid when the parent advances to a new generation.
func (n *Node) Parent() *Node {
	if n.parent != nil && n.parentGen != n.parent.gen {
		n.parent = nil
	}
	return n.parent
}

// SetChildren installs an identity-ordered list of children. Callers moving
// nodes between parents must remove them from their old list first.
// Preserve the current Children slice until calling this method; only
// full solves support changes made directly to Children.
func (n *Node) SetChildren(kids []*Node) {
	if slices.Equal(n.Children, kids) {
		for _, child := range kids {
			child.parent = n
			child.parentGen = n.gen
		}
		return
	}
	for _, child := range kids {
		if child.Parent() != n && child.arranged {
			child.invalidateSubtree()
		}
	}
	for _, child := range n.Children {
		if child.parent == n {
			child.parent = nil
		}
	}
	for _, child := range kids {
		child.parent = n
		child.parentGen = n.gen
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
	if parentStyleChanged(old, s) {
		if p := n.Parent(); p != nil {
			p.MarkDirty()
		}
		// A leaf callback may read its own style, even fields that
		// otherwise only participate in its parent's layout.
		if n.Measure != nil && len(n.Children) == 0 {
			n.MarkDirty()
		}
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
	for p := n.Parent(); p != nil; p = p.Parent() {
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
