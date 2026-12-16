package graph

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
)

func TestDiagramGraphMutationShows(t *testing.T) {
	g := &Graph{Nodes: []Node{{ID: "a", Label: "A"}}}
	var root, sibling int
	d := ui.NewDriver(func(c *ui.Context) {
		root++
		ui.Scope(c, "graph", func() { Diagram(c, g).Show() })
		ui.Scope(c, "sibling", func() { sibling++ })
	}, ui.DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Frame()
	before, ok := d.A11yFind(a11y.RoleGroup, d.Runner().Context().Locale().Graph.Diagram)
	if !ok {
		t.Fatal("diagram summary missing")
	}
	description := before.Description
	g.Nodes = append(g.Nodes, Node{ID: "b", Label: "B"})
	Layout(g, LayoutOptions{})
	if !d.NeedsFrame() {
		t.Fatal("layout did not request a frame")
	}
	d.Frame()
	after, ok := d.A11yFind(a11y.RoleGroup, d.Runner().Context().Locale().Graph.Diagram)
	if !ok || after.Description == description || root != 1 || sibling != 1 {
		t.Fatalf("summary=%v root=%d sibling=%d", after, root, sibling)
	}
}
