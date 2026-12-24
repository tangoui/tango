package ui

import (
	"slices"

	"github.com/tangoui/tango/ui/internal/reactive"
)

// widgetTree retains the derived view at the widget's identity.
type widgetTree[V any] struct {
	tree     TreeView[string, V]
	input    reactiveTreeInput[V]
	expanded *Collection[string, struct{}]
	local    *Collection[string, struct{}]
	flat     View[string, FlatRow[string, V]]
}

// Only trees constructed by Children expose a direct lookup in the source.
type reactiveTreeInput[V any] struct {
	tree operatorTree[string, V]
	ok   bool
}

func (t *widgetTree[V]) use(tree TreeView[string, V], expanded *Collection[string, struct{}]) {
	if expanded == nil {
		if t.local == nil {
			t.local = NewCollection[string, struct{}]()
		}
		expanded = t.local
	}
	if reactiveEqual(t.tree, tree) && t.expanded == expanded {
		return
	}
	impl, ok := tree.(operatorTree[string, V])
	t.tree, t.input, t.expanded = tree, reactiveTreeInput[V]{impl, ok}, expanded
	t.flat = flattenView(tree, expanded)
}

func (t *widgetTree[V]) open(c *Context, key string) bool {
	_, ok := t.expanded.Get(c, key)
	return ok
}

func (t *widgetTree[V]) setOpen(c *Context, key string, open, accordion bool) {
	if t.open(c, key) == open {
		return
	}
	if !open {
		t.expanded.Remove(key)
		return
	}
	var others []string
	if accordion {
		siblings := t.siblings(c, key)
		for _, entry := range t.expanded.Peek() {
			if entry.Key != key && siblings.IndexOf(c, entry.Key) >= 0 {
				others = append(others, entry.Key)
			}
		}
	}
	t.expanded.Batch(func(b *Batch[string, struct{}]) {
		for _, sibling := range others {
			b.Remove(sibling)
		}
		reactive.InsertMissing(b, key, struct{}{})
	})
}

func (t *widgetTree[V]) children(c *Context, key string) int {
	if children := t.tree.ChildrenOf(key); children != nil {
		return children.Len(c)
	}
	return 0
}

func (t *widgetTree[V]) at(c *Context, i int) FlatRow[string, V] {
	_, row := t.flat.At(c, i)
	return row
}

func (t *widgetTree[V]) siblings(c *Context, key string) View[string, V] {
	if parent, ok := t.parent(c, key); ok {
		return t.tree.ChildrenOf(parent)
	}
	return t.tree.Roots()
}

func (t *widgetTree[V]) get(c *Context, key string) (V, bool) {
	if t.input.ok {
		return t.input.tree.source.Get(c, key)
	}
	var val V
	found := t.walk(c, func(branch View[string, V], _ string) bool {
		var ok bool
		val, ok = branch.Get(c, key)
		return ok
	})
	return val, found
}

func (t *widgetTree[V]) parent(c *Context, key string) (string, bool) {
	if t.input.ok {
		return t.input.tree.tree.Parent(c.graph, key)
	}
	var parent string
	found := t.walk(c, func(branch View[string, V], p string) bool {
		if branch.IndexOf(c, key) < 0 {
			return false
		}
		parent = p
		return true
	})
	return parent, found && parent != ""
}

func (t *widgetTree[V]) walk(c *Context, stop func(View[string, V], string) bool) bool {
	var visit func(View[string, V], string) bool
	visit = func(view View[string, V], parent string) bool {
		if view == nil {
			return false
		}
		n := view.Len(c)
		if stop(view, parent) {
			return true
		}
		for i := range n {
			k := view.KeyAt(c, i)
			if visit(t.tree.ChildrenOf(k), k) {
				return true
			}
		}
		return false
	}
	return visit(t.tree.Roots(), "")
}

func treeSnapshot[V any](c *Context, tree TreeView[string, V], adapt func(string, V, []V) V) []V {
	var branch func(View[string, V]) []V
	branch = func(view View[string, V]) []V {
		if view == nil {
			return nil
		}
		n := view.Len(c)
		if n == 0 {
			return nil
		}
		out := make([]V, n)
		view.Range(c, 0, n, func(i int, key string, value V) bool {
			out[i] = adapt(key, value, branch(tree.ChildrenOf(key)))
			return true
		})
		return out
	}
	return branch(tree.Roots())
}

func setTreeExpansion(expanded *Collection[string, struct{}], keys []string) {
	items := make([]Entry[string, struct{}], 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		if _, duplicate := seen[key]; !duplicate {
			seen[key] = struct{}{}
			items = append(items, Entry[string, struct{}]{Key: key})
		}
	}
	expanded.Reset(items)
}

func (t *widgetTree[V]) expandAll(c *Context) {
	var keys []string
	t.walk(c, func(branch View[string, V], parent string) bool {
		if parent != "" && branch.Len(c) != 0 {
			keys = append(keys, parent)
		}
		return false
	})
	setTreeExpansion(t.expanded, keys)
}

func treeExpansionKeys(c *Context, source *Collection[string, struct{}]) []string {
	keys := make([]string, source.Len(c))
	source.Range(c, 0, len(keys), func(i int, key string, _ struct{}) bool {
		keys[i] = key
		return true
	})
	return keys
}

func treeNodeView(nodes []TreeNode) operatorTree[string, TreeNode] {
	return nestedTreeView(nodes, func(node TreeNode) (string, []TreeNode) {
		return node.Key, node.Children
	}, treeNodeWithChildren)
}

func treeSelectNodeView(nodes []TreeSelectNode) operatorTree[string, TreeSelectNode] {
	return nestedTreeView(nodes, func(node TreeSelectNode) (string, []TreeSelectNode) {
		return node.Value, node.Children
	}, treeSelectNodeWithChildren)
}

func nestedTreeView[V any](nodes []V, shape func(V) (string, []V), adapt func(string, V, []V) V) operatorTree[string, V] {
	var items []Entry[string, V]
	type parentKey struct {
		key string
		ok  bool
	}
	parents := make(map[string]parentKey)
	var visit func([]V, parentKey)
	visit = func(nodes []V, parent parentKey) {
		for _, node := range nodes {
			key, children := shape(node)
			if _, duplicate := parents[key]; duplicate {
				continue
			}
			parents[key] = parent
			items = append(items, Entry[string, V]{key, adapt(key, node, nil)})
			visit(children, parentKey{key, true})
		}
	}
	visit(nodes, parentKey{})
	return childrenView(newCollectionFromOwnedEntries(items), func(k string, _ V) (string, bool) {
		p := parents[k]
		return p.key, p.ok
	})
}

func newTreeExpansion(keys []string) *Collection[string, struct{}] {
	expanded := NewCollection[string, struct{}]()
	setTreeExpansion(expanded, keys)
	return expanded
}

type nestedTreeWidget[V any] struct {
	model widgetTree[V]
	data  widgetSliceVersion
	keys  []string
}

func (t *nestedTreeWidget[V]) sync(c *Context, nodes []V, version widgetSliceVersion, convert func([]V) operatorTree[string, V], expanded []string) *widgetTree[V] {
	if t.model.tree == nil || version.source == nil || t.data != version {
		t.model.use(convert(nodes), nil)
		t.data = version
	}
	if !slices.Equal(t.keys, expanded) {
		setTreeExpansion(t.model.expanded, expanded)
		t.keys = append(t.keys[:0], expanded...)
	}
	return &t.model
}
