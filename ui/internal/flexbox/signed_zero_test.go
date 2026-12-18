package flexbox

import (
	"math"
	"testing"

	"github.com/tangoui/tango/ui/layout"
)

func TestSignedZeroAbsolutePositionMatchesFull(t *testing.T) {
	root := &Node{}
	n := &Node{}
	Apply(&n.Style, layout.Abs(0, 0, layout.Unset, layout.Unset), layout.W(12), layout.H(20))
	root.SetChildren([]*Node{n})
	Solve(root, 100, 100)
	style := n.Style
	style.Pos.Left = math.Float32frombits(1 << 31)
	n.SetStyle(style)
	SolveIncremental(root, 100, 100)
	got := math.Float32bits(n.Rect.X)
	peer := &Node{Style: style}
	full := &Node{Children: []*Node{peer}}
	Solve(full, 100, 100)
	if want := math.Float32bits(peer.Rect.X); got != want {
		t.Fatalf("absolute X bits: incremental %#08x, full %#08x", got, want)
	}
}

func TestSignedZeroForcedConstraintMatchesFull(t *testing.T) {
	root := &Node{}
	SolveAt(root, 0, 20, true, true)
	width := math.Float32frombits(1 << 31)
	SolveAtIncremental(root, width, 20, true, true)
	full := &Node{}
	SolveAt(full, width, 20, true, true)
	if got, want := math.Float32bits(root.Rect.W), math.Float32bits(full.Rect.W); got != want {
		t.Fatalf("forced root width bits: incremental %#08x, full %#08x", got, want)
	}
}
