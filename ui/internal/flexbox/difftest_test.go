package flexbox

import (
	"fmt"
	"math"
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
		ScrollX: r.IntN(5) == 0, ScrollY: r.IntN(5) == 0,
		NoStretch: r.IntN(5) == 0, NoMirror: r.IntN(5) == 0,
		Absolute: r.IntN(5) == 0, Pos: Pos{Left: layout.Unset, Right: layout.Unset, Top: layout.Unset, Bottom: layout.Unset},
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
	switch r.IntN(14) {
	case 0:
		style := randomStyle(r)
		for _, tree := range trees {
			tree[index].SetStyle(style)
		}
		return "style"
	case 1:
		return mutateMeasuredLeaf(r, trees, "measurement", func(*Node) bool { return true })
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
	case 7:
		return mutateMeasuredLeaf(r, trees, "rtl-grandchild", func(n *Node) bool {
			return n.parent != nil && n.parent.parent != nil && n.parent.parent.RTL
		})
	case 8:
		return mutateMeasuredLeaf(r, trees, "scroll-content", func(n *Node) bool {
			return n.parent != nil && (n.parent.ScrollX || n.parent.ScrollY)
		})
	case 9:
		var candidates []int
		for i, n := range nodes {
			if i != 0 && n.Absolute {
				candidates = append(candidates, i)
			}
		}
		if len(candidates) == 0 {
			return "noop"
		}
		index = candidates[r.IntN(len(candidates))]
		x := float32(r.IntN(80))
		for _, tree := range trees {
			s := tree[index].Style
			s.Pos.Left = x
			tree[index].SetStyle(s)
		}
		return "absolute-pos"
	case 10:
		return mutateMeasuredLeaf(r, trees, "absolute-inner", func(n *Node) bool {
			for p := n.parent; p != nil; p = p.parent {
				if p.Absolute {
					return true
				}
			}
			return false
		})
	case 11:
		if len(nodes[index].Children) == 0 {
			return "noop"
		}
		for _, tree := range trees {
			n := tree[index]
			kids := append([]*Node(nil), n.Children...)
			kids[0].MarkDirty()
			n.SetChildren(kids[1:])
			kids[0].MarkDirty()
			n.SetChildren(kids)
		}
		return "reattach"
	case 12:
		var candidates []int
		for i, n := range nodes {
			if i != 0 && n.Absolute {
				candidates = append(candidates, i)
			}
		}
		if len(candidates) == 0 {
			return "noop"
		}
		index = candidates[r.IntN(len(candidates))]
		for _, tree := range trees {
			n := tree[index]
			style := n.Style
			style.Pos.Left = toggleZero(style.Pos.Left)
			n.SetStyle(style)
		}
		return "signed-zero-offset"
	case 13:
		return "signed-zero-width"
	default:
		return "resize"
	}
}

// toggleZero switches the zero sign, or sets a nonzero input to +0.
func toggleZero(v float32) float32 {
	if math.Float32bits(v) == 0 {
		return math.Float32frombits(1 << 31)
	}
	return 0
}

func rectBits(r geom.Rect) [4]uint32 {
	return [4]uint32{math.Float32bits(r.X), math.Float32bits(r.Y), math.Float32bits(r.W), math.Float32bits(r.H)}
}

func sizeBits(s geom.Size) [2]uint32 {
	return [2]uint32{math.Float32bits(s.W), math.Float32bits(s.H)}
}

func mutateMeasuredLeaf(r *rand.Rand, trees [][]*Node, kind string, match func(*Node) bool) string {
	var choices []int
	for i, n := range trees[0] {
		if len(n.Children) == 0 && match(n) {
			choices = append(choices, i)
		}
	}
	if len(choices) == 0 {
		return "noop"
	}
	index := choices[r.IntN(len(choices))]
	measure := randomMeasurement(r)
	for _, tree := range trees {
		tree[index].Measure = measure
		tree[index].MarkDirty()
		tree[index].MarkDirty()
	}
	return kind
}

func assertSameLayout(t *testing.T, got, want *Node) {
	t.Helper()
	assertLayoutAt(t, got, want, "root")
}

func assertLayoutAt(t *testing.T, got, want *Node, label string) {
	t.Helper()
	var walk func(*Node, *Node, string)
	walk = func(a, b *Node, path string) {
		if rectBits(a.Rect) != rectBits(b.Rect) || sizeBits(a.Content) != sizeBits(b.Content) || len(a.Children) != len(b.Children) {
			t.Fatalf("%s: incremental rect=%+v content=%+v children=%d; full rect=%+v content=%+v children=%d; style=%+v", path, a.Rect, a.Content, len(a.Children), b.Rect, b.Content, len(b.Children), a.Style)
		}
		for i, c := range a.Children {
			walk(c, b.Children[i], fmt.Sprintf("%s/%d", path, i))
		}
	}
	walk(got, want, label)
}

func TestIncrementalMatchesFullRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(0x5173, 0x46))
	counts := map[string]int{}
	nodeComparisons := 0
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
			if kind == "signed-zero-width" {
				w = toggleZero(w)
			}
			SolveIncremental(a, w, h)
			b = cloneTree(b)
			Solve(b, w, h)
			nodeComparisons += len(flatten(a))
			assertLayoutAt(t, a, b, fmt.Sprintf("trial %d step %d %s root", trial, step, kind))
		}
	}
	t.Logf("mutations: %v; node comparisons: %d", counts, nodeComparisons)
}

func TestSolveAtIncrementalMatchesFullRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(0x5173, 0x47))
	counts := map[string]int{}
	for trial := 0; trial < 100; trial++ {
		a := randomTree(r, 100)
		b := cloneTree(a)
		w, h := float32(640), float32(480)
		fw, fh := false, false
		SolveAt(a, w, h, fw, fh)
		SolveAt(b, w, h, fw, fh)
		for step := 0; step < 50; step++ {
			kind := mutate(r, a, b)
			counts[kind]++
			if kind == "resize" {
				w, h = float32(200+r.IntN(700)), float32(200+r.IntN(600))
				fw, fh = r.IntN(2) == 0, r.IntN(2) == 0
			}
			if kind == "signed-zero-width" {
				w, fw = toggleZero(w), true
			}
			got := SolveAtIncremental(a, w, h, fw, fh)
			b = cloneTree(b)
			want := SolveAt(b, w, h, fw, fh)
			if sizeBits(got) != sizeBits(want) {
				t.Fatalf("trial %d step %d %s: overlay size %v vs %v", trial, step, kind, got, want)
			}
			assertLayoutAt(t, a, b, fmt.Sprintf("overlay trial %d step %d %s root", trial, step, kind))
		}
	}
	t.Logf("overlay mutations: %v", counts)
}
