package flexbox

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func TestMarkDirtyPropagatesOnceUpward(t *testing.T) {
	root, branch, a, b := &Node{}, &Node{}, &Node{}, &Node{}
	root.SetChildren([]*Node{branch})
	branch.SetChildren([]*Node{a, b})
	for _, n := range []*Node{root, branch, a, b} {
		n.dirtySelf, n.dirtyDesc = false, false
	}
	if visits := a.markDirty(); visits != 2 {
		t.Fatalf("first mark visited %d ancestors, want 2", visits)
	}
	for _, n := range []*Node{root, branch} {
		if self, desc := n.Dirty(); self || !desc {
			t.Fatalf("ancestor flags = %v, %v", self, desc)
		}
	}
	if self, desc := a.Dirty(); !self || desc {
		t.Fatalf("leaf flags = %v, %v", self, desc)
	}
	if visits := b.markDirty(); visits != 1 {
		t.Fatalf("second mark visited %d ancestors, want 1", visits)
	}
	if visits := b.markDirty(); visits != 0 {
		t.Fatalf("repeated mark visited %d ancestors, want 0", visits)
	}
}

func TestSetChildrenDetectsIdentityChange(t *testing.T) {
	root, a, b, c := &Node{}, &Node{}, &Node{}, &Node{}
	for _, tc := range []struct {
		kids  []*Node
		dirty bool
	}{
		{[]*Node{a, b}, true},
		{[]*Node{a, b}, false},
		{[]*Node{b, a}, true},
		{[]*Node{b, a, c}, true},
		{[]*Node{a, c}, true},
		{nil, true},
		{nil, false},
	} {
		root.dirtySelf, root.dirtyDesc = false, false
		root.SetChildren(tc.kids)
		if self, _ := root.Dirty(); self != tc.dirty {
			t.Fatalf("children %v: dirty = %v, want %v", tc.kids, self, tc.dirty)
		}
		for _, child := range []*Node{a, b, c} {
			var want *Node
			for _, k := range tc.kids {
				if k == child {
					want = root
				}
			}
			if child.Parent() != want {
				t.Fatalf("child %p parent = %p, want %p", child, child.Parent(), want)
			}
		}
	}
}

func TestSetStyleClassifiesParentFields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Style)
		parent bool
		self   bool
	}{
		{"Margin", func(s *Style) { s.Margin.Left = 1 }, true, false},
		{"Grow", func(s *Style) { s.Grow = 1 }, true, false},
		{"Shrink", func(s *Style) { s.Shrink = 1 }, true, false},
		{"Basis", func(s *Style) { s.Basis = 1 }, true, false},
		{"HasBasis", func(s *Style) { s.HasBasis = true }, true, false},
		{"AlignSelf", func(s *Style) { s.AlignSelf = layout.AlignEnd }, true, false},
		{"Absolute", func(s *Style) { s.Absolute = true }, true, false},
		{"Pos", func(s *Style) { s.Pos.Left = 3 }, true, false},
		{"NoMirror", func(s *Style) { s.NoMirror = true }, true, false},
		{"NoStretch", func(s *Style) { s.NoStretch = true }, true, false},
		{"Width", func(s *Style) { s.Width = 10 }, true, true},
		{"Height", func(s *Style) { s.Height = 10 }, true, true},
		{"MinW", func(s *Style) { s.MinW = 10 }, true, true},
		{"MinH", func(s *Style) { s.MinH = 10 }, true, true},
		{"MaxW", func(s *Style) { s.MaxW = 10 }, true, true},
		{"MaxH", func(s *Style) { s.MaxH = 10 }, true, true},
		{"Padding", func(s *Style) { s.Padding = geom.Insets{Left: 1} }, false, true},
		{"RTL", func(s *Style) { s.RTL = true }, false, true},
		{"same with unset Pos", func(s *Style) {}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child := &Node{Style: Style{Pos: Pos{Left: layout.Unset, Top: layout.Unset, Right: layout.Unset, Bottom: layout.Unset}}}
			parent := &Node{}
			parent.SetChildren([]*Node{child})
			parent.dirtySelf, parent.dirtyDesc = false, false
			s := child.Style
			tc.change(&s)
			child.SetStyle(s)
			if self, _ := parent.Dirty(); self != tc.parent {
				t.Errorf("parent self = %v, want %v", self, tc.parent)
			}
			if self, _ := child.Dirty(); self != tc.self {
				t.Errorf("child self = %v, want %v", self, tc.self)
			}
		})
	}
}
