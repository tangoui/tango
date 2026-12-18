package flexbox

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

func randomStyle(r *rand.Rand) Style {
	s := Style{
		Dir: layout.Direction(r.IntN(3)), Align: layout.Align(r.IntN(5)),
		Justify: layout.Justify(r.IntN(6)), AlignSelf: layout.Align(r.IntN(5)),
		Gap: float32(r.IntN(7)), LineGap: float32(r.IntN(5)),
		Padding: geom.Insets{Left: float32(r.IntN(5)), Top: float32(r.IntN(5))},
		Margin:  geom.Insets{Left: float32(r.IntN(5)), Bottom: float32(r.IntN(5))},
		Wrap:    r.IntN(3) == 0, RTL: r.IntN(3) == 0,
		ScrollX: r.IntN(8) == 0, ScrollY: r.IntN(8) == 0,
		NoStretch: r.IntN(5) == 0, NoMirror: r.IntN(5) == 0,
		Absolute: r.IntN(7) == 0, Pos: Pos{Left: layout.Unset, Right: layout.Unset, Top: layout.Unset, Bottom: layout.Unset},
	}
	if r.IntN(3) == 0 {
		s.Width = float32(10 + r.IntN(110))
	}
	if r.IntN(3) == 0 {
		s.Height = float32(10 + r.IntN(90))
	}
	if r.IntN(4) == 0 {
		s.MinW, s.MinH = 5, 5
	}
	if r.IntN(4) == 0 {
		s.MaxW, s.MaxH = 100, 90
	}
	if r.IntN(4) == 0 {
		s.Grow = float32(1 + r.IntN(3))
	}
	if r.IntN(4) == 0 {
		s.Shrink = float32(1 + r.IntN(3))
	}
	if r.IntN(5) == 0 {
		s.HasBasis, s.Basis = true, float32(r.IntN(90))
	}
	if s.Absolute {
		s.Pos.Left = float32(r.IntN(10))
		if r.IntN(2) == 0 {
			s.Pos.Right = float32(r.IntN(10))
		}
		s.Pos.Top = float32(r.IntN(10))
	}
	return s
}

func randomMeasurement(r *rand.Rand) func(float32, float32) geom.Size {
	width, height := float32(10+r.IntN(180)), float32(5+r.IntN(20))
	return func(w, h float32) geom.Size {
		line := max(1, min(width, w))
		// Include constraint-dependent line wrapping and height clipping.
		return geom.Size{W: line, H: min(height*float32(int(width/line+0.999)), h)}
	}
}

func randomTree(r *rand.Rand, size int) *Node {
	root := &Node{Style: randomStyle(r)}
	nodes := []*Node{root}
	for i := 1; i < size; i++ {
		p := nodes[r.IntN(len(nodes))]
		for len(p.Children) >= 5 {
			p = nodes[r.IntN(len(nodes))]
		}
		child := &Node{Style: randomStyle(r), Measure: randomMeasurement(r)}
		p.Children = append(p.Children, child)
		nodes = append(nodes, child)
	}
	return root
}

func cloneTree(n *Node) *Node {
	c := &Node{Style: n.Style, Measure: n.Measure}
	for _, child := range n.Children {
		c.Children = append(c.Children, cloneTree(child))
	}
	return c
}

func flatten(n *Node) []*Node {
	out := []*Node{n}
	for _, child := range n.Children {
		out = append(out, flatten(child)...)
	}
	return out
}

func mutate(r *rand.Rand, roots ...*Node) string {
	trees := make([][]*Node, len(roots))
	for i, root := range roots {
		trees[i] = flatten(root)
	}
	nodes := trees[0]
	index := r.IntN(len(nodes))
	switch r.IntN(7) {
	case 0:
		style := randomStyle(r)
		for _, tree := range trees {
			tree[index].SetStyle(style)
		}
		return "style"
	case 1:
		measure := randomMeasurement(r)
		for _, tree := range trees {
			tree[index].Measure = measure
			tree[index].MarkDirty()
		}
		return "measurement"
	case 2:
		child := &Node{Style: randomStyle(r), Measure: randomMeasurement(r)}
		for _, tree := range trees {
			n := tree[index]
			n.SetChildren(append(append([]*Node(nil), n.Children...), cloneTree(child)))
		}
		return "insert"
	case 3:
		if len(nodes[index].Children) == 0 {
			return "noop"
		}
		k := r.IntN(len(nodes[index].Children))
		for _, tree := range trees {
			n := tree[index]
			kids := append([]*Node(nil), n.Children...)
			n.SetChildren(append(kids[:k], kids[k+1:]...))
		}
		return "delete"
	case 4:
		if len(nodes[index].Children) < 2 {
			return "noop"
		}
		for _, tree := range trees {
			n := tree[index]
			kids := append([]*Node(nil), n.Children...)
			kids[0], kids[1] = kids[1], kids[0]
			n.SetChildren(kids)
		}
		return "reorder"
	case 5:
		if len(nodes[index].Children) == 0 {
			return "noop"
		}
		target := r.IntN(len(nodes))
		child := nodes[index].Children[0]
		for _, desc := range flatten(child) {
			if nodes[target] == desc {
				return "noop"
			}
		}
		if index == target {
			return "noop"
		}
		for _, tree := range trees {
			src, dst := tree[index], tree[target]
			c := src.Children[0]
			src.SetChildren(append([]*Node(nil), src.Children[1:]...))
			dst.SetChildren(append(append([]*Node(nil), dst.Children...), c))
		}
		return "move"
	default:
		return "resize"
	}
}

func assertSameLayout(t *testing.T, got, want *Node) {
	t.Helper()
	var walk func(*Node, *Node, string)
	walk = func(a, b *Node, path string) {
		if a.Rect != b.Rect || a.Content != b.Content || len(a.Children) != len(b.Children) {
			t.Fatalf("%s: incremental rect=%+v content=%+v children=%d; full rect=%+v content=%+v children=%d; style=%+v", path, a.Rect, a.Content, len(a.Children), b.Rect, b.Content, len(b.Children), a.Style)
		}
		for i, c := range a.Children {
			walk(c, b.Children[i], fmt.Sprintf("%s/%d", path, i))
		}
	}
	walk(got, want, "root")
}

func TestIncrementalMatchesFullRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(0x5173, 0x46))
	counts := map[string]int{}
	for trial := 0; trial < 1000; trial++ {
		a := randomTree(r, 200)
		b := cloneTree(a)
		w, h := float32(640), float32(480)
		Solve(a, w, h)
		Solve(b, w, h)
		for step := 0; step < 50; step++ {
			kind := mutate(r, a, b)
			counts[kind]++
			if kind == "resize" {
				w, h = float32(200+r.IntN(700)), float32(200+r.IntN(600))
			}
			SolveIncremental(a, w, h)
			b = cloneTree(b)
			Solve(b, w, h)
			t.Run(fmt.Sprintf("%d/%d/%s", trial, step, kind), func(t *testing.T) { assertSameLayout(t, a, b) })
			if t.Failed() {
				return
			}
		}
	}
	t.Logf("mutations: %v", counts)
}
