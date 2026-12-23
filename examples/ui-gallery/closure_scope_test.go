package main

import (
	"reflect"
	"testing"

	"github.com/tangoui/tango/examples/ui-gallery/gallery"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

type retainedNode struct {
	id, parent uint64
	kind       string
	label      string
	rect       geom.Rect
}

func TestTreeVirtualScrollScope(t *testing.T) {
	for _, p := range gallery.Pages() {
		if p.Name != "TreeVirtual" {
			continue
		}
		r, _ := newGalleryRunner(p)
		defer r.Close()
		before := scopeRuns(r)
		// The timing fixture sends this event outside the tree.
		galleryInteract(r, 0)
		if n := scopeRuns(r) - before; n != 0 {
			t.Errorf("unrelated scroll ran %d scopes, want 0", n)
		}
		var viewport geom.Rect
		for _, n := range galleryNodes(r) {
			if n.kind == "tree" {
				viewport = n.rect
				break
			}
		}
		if viewport.Empty() {
			t.Fatal("tree viewport missing")
		}
		root := reflect.ValueOf(r.Context()).Elem().FieldByName("rootScope").Elem()
		before = root.FieldByName("runs").Uint()
		r.HandleEvent(input.Scroll{Pos: viewport.Center(), DY: 120})
		settleGalleryScopes(t, r)
		if n := root.FieldByName("runs").Uint() - before; n != 0 {
			t.Errorf("tree scroll ran page scope %d times, want 0", n)
		}
		nodes, ops := galleryNodes(r), drawingOps(r.List())
		r.Invalidate()
		settleGalleryScopes(t, r)
		if !reflect.DeepEqual(nodes, galleryNodes(r)) || !reflect.DeepEqual(ops, drawingOps(r.List())) {
			t.Error("scrolled tree or row count differs from full rebuild")
		}
		return
	}
	t.Fatal("TreeVirtual page missing")
}

func galleryNodes(r *ui.Runner) []retainedNode {
	ctx := reflect.ValueOf(r.Context()).Elem()
	var nodes []retainedNode
	var visit func(reflect.Value, uint64)
	visit = func(p reflect.Value, parent uint64) {
		n := p.Elem()
		id := n.FieldByName("id").Uint()
		rect, _ := r.Context().RectOf(ui.ID(id))
		nodes = append(nodes, retainedNode{id, parent, n.FieldByName("kind").String(), n.FieldByName("label").String(), rect})
		kids := n.FieldByName("kids")
		for i := 0; i < kids.Len(); i++ {
			visit(kids.Index(i), id)
		}
	}
	visit(ctx.FieldByName("root"), 0)
	overlays := ctx.FieldByName("overlays")
	for i := 0; i < overlays.Len(); i++ {
		visit(overlays.Index(i).Elem().FieldByName("root"), 0)
	}
	return nodes
}

func TestTransferTreeSourceIdleDoesNotRebuild(t *testing.T) {
	for _, p := range gallery.Pages() {
		if p.Name != "TransferAdvanced" {
			continue
		}
		r, _ := newGalleryRunner(p)
		defer r.Close()
		before := scopeRuns(r)
		for range 40 {
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
		}
		if runs := scopeRuns(r) - before; runs != 0 {
			t.Fatalf("TransferAdvanced ran %d scopes over 40 idle frames, want 0", runs)
		}
		return
	}
	t.Fatal("TransferAdvanced page missing")
}

func TestGalleryScopedFramesMatchFullRebuild(t *testing.T) {
	for _, p := range gallery.Pages() {
		if gallery.IsVariant(p) {
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			prepareCodeEditorHighlighting(t, p.Name)
			r, _ := newGalleryRunner(p)
			defer r.Close()
			r.EnableAccessibility(true)
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			galleryInteract(r, 0)
			settleGalleryScopes(t, r)
			nodes, tree, ops := galleryNodes(r), r.AccessibilityTree(), drawingOps(r.List())
			// Force a host rebuild for comparison with retained scopes.
			r.Invalidate()
			if err := r.Frame(); err != nil {
				t.Fatal(err)
			}
			settleGalleryScopes(t, r)
			if !reflect.DeepEqual(nodes, galleryNodes(r)) {
				next := galleryNodes(r)
				t.Errorf("node tree differs between scoped frame and full rebuild (%d vs %d)", len(nodes), len(next))
				for i := 0; i < min(len(nodes), len(next)); i++ {
					if nodes[i] != next[i] {
						t.Logf("first difference at %d: %+v vs %+v", i, nodes[i], next[i])
						break
					}
				}
			}
			if !reflect.DeepEqual(tree, r.AccessibilityTree()) {
				next := r.AccessibilityTree()
				t.Errorf("accessibility tree differs between scoped frame and full rebuild (%d vs %d)", tree.Len(), next.Len())
				for _, node := range tree.Nodes() {
					if peer := next.Node(node.ID); !reflect.DeepEqual(peer, node) {
						t.Logf("first difference: %#v vs %#v", node, peer)
						break
					}
				}
			}
			if !reflect.DeepEqual(ops, drawingOps(r.List())) {
				t.Error("drawing operations differ between scoped frame and full rebuild")
			}
		})
	}
}

// Drain geometry follow-ups at the same clock time on both sides. A
// virtual list can only measure its new window after layout.
func settleGalleryScopes(t *testing.T, r *ui.Runner) {
	t.Helper()
	for range 8 {
		before := scopeRuns(r)
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
		if scopeRuns(r) == before && !r.Animating() {
			return
		}
	}
}
