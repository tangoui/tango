//go:build tango_dev

package ui

import (
	"flag"
	"fmt"
	"log"
	"math"
	"os"

	"github.com/tangoui/tango/ui/internal/flexbox"
)

type layoutShadow struct {
	nodes map[*flexbox.Node]*flexbox.Node
}

func (c *Context) checkingLayoutShadow() bool { return c.layoutShadow.nodes != nil }

func (c *Context) layoutBoxNode(n *node) *flexbox.Node {
	if clone := c.layoutShadow.nodes[&n.ln]; clone != nil {
		return clone
	}
	return &n.ln
}

func (c *Context) compareLayoutShadow(root *node, solve func()) {
	if c.runner == nil || c.runner.win == nil || c.runner.layoutFull || c.checkingLayoutShadow() {
		return
	}
	switch os.Getenv("TANGO_LAYOUT_SHADOW") {
	case "0":
		return
	case "1":
	default:
		if flag.Lookup("test.v") == nil {
			return
		}
	}
	actual := &root.ln
	expected := cloneLayoutTree(actual)
	nodes := make(map[*flexbox.Node]*flexbox.Node)
	var index func(*flexbox.Node, *flexbox.Node)
	index = func(a, b *flexbox.Node) {
		nodes[a] = b
		for i, child := range a.Children {
			index(child, b.Children[i])
		}
	}
	index(actual, expected)
	func() {
		c.layoutShadow.nodes = nodes
		defer func() { c.layoutShadow.nodes = nil }()
		solve()
	}()

	var compare func(*flexbox.Node, *flexbox.Node, string)
	compare = func(a, b *flexbox.Node, path string) {
		actual, expected := layoutValues(a), layoutValues(b)
		if a.Deferred() {
			actual[4], actual[5] = expected[4], expected[5]
		}
		if actual != expected {
			name, id := "", ID(0)
			if n, ok := a.Ref.(*node); ok {
				name, id = n.kind, n.id
			}
			message := fmt.Sprintf("layout shadow %s kind=%q id=%x: incremental rect=%+v content=%+v, full rect=%+v content=%+v",
				path, name, id, a.Rect, a.Content, b.Rect, b.Content)
			if purityReport != nil {
				purityReport(message)
			} else {
				log.Print(message)
			}
		}
		if a.Deferred() {
			return
		}
		for i, child := range a.Children {
			compare(child, b.Children[i], fmt.Sprintf("%s/%d", path, i))
		}
	}
	compare(actual, expected, "root")
}

func layoutValues(n *flexbox.Node) [6]uint32 {
	r, s := n.Rect, n.Content
	return [6]uint32{math.Float32bits(r.X), math.Float32bits(r.Y), math.Float32bits(r.W),
		math.Float32bits(r.H), math.Float32bits(s.W), math.Float32bits(s.H)}
}
