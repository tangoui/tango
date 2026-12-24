package ui

import (
	"github.com/tangoui/tango/ui/internal/reactive"
	"github.com/tangoui/tango/ui/theme"
)

type propertyKind uint8

const (
	propertyText propertyKind = iota
	propertyColor
	propertyBackground
)

type propertyBinding struct {
	observer reactive.Observer
	next     *propertyBinding
	kind     propertyKind
}

func (c *Context) bindProperty(n *node, kind propertyKind, site propertyBindingSite, apply func(initial bool)) {
	c.unbindProperty(n, kind)
	binding := &propertyBinding{kind: kind, next: n.bindings}
	n.bindings = binding
	initial := true
	c.graph.InitObserver(&binding.observer, 0, func() {
		capture := c.signalCapture
		c.signalCapture = nil
		defer func() { c.signalCapture = capture }()
		if n.env != nil && n.env != c.env {
			prev, theme := c.enterEnv(n.env)
			defer c.leaveEnv(prev, theme)
		}
		before := c.beginPropertyEvaluation(site)
		defer c.finishPropertyEvaluation(before)
		apply(initial)
		initial = false
	})
	// These observers publish node-local updates before layout and paint.
	if c.paintObservers == nil {
		c.paintObservers = make(map[*reactive.Observer]bool)
	}
	c.paintObservers[&binding.observer] = true
	registered := false
	defer func() {
		if !registered {
			c.unbindProperty(n, kind)
		}
	}()
	binding.observer.Run()
	registered = binding.observer.HasSources()
}

func (c *Context) unbindProperty(n *node, kind propertyKind) {
	for link := &n.bindings; *link != nil; link = &(*link).next {
		b := *link
		if b.kind == kind {
			*link = b.next
			c.disposePropertyBinding(b)
			return
		}
	}
}

func (c *Context) disposePropertyBinding(b *propertyBinding) {
	b.observer.Dispose()
	delete(c.paintObservers, &b.observer)
}

func (c *Context) retirePropertyBindings(n *node) {
	for b := n.bindings; b != nil; b = b.next {
		c.disposePropertyBinding(b)
	}
	n.bindings = nil
}

// TextOf adds a paragraph whose text follows the signals read by value.
// The callback may read data and must not change signals or create widgets.
func TextOf(c *Context, value func() string) *Label {
	return bindText(c, propertyCallsite(), value)
}

func bindText(c *Context, site propertyBindingSite, value func() string) *Label {
	label := Text(c, "")
	c.bindProperty(label.n, propertyText, site, func(initial bool) {
		next := value()
		if next == label.s {
			return
		}
		n := label.n
		label.s, n.label = next, next
		if !initial {
			if _, ok := n.measureKey.(retainedLabelKey); ok {
				label.measureMemo = label.measureInputs()
			}
			if n.ln.MeasuredSizeChanged() {
				n.ln.MarkDirty()
			}
			c.resolvePaintKey(n)
			c.markPaintDirty(n)
		}
	})
	return label
}

// ColorOf sets the text color from the signals read by value.
func (t *Label) ColorOf(value func() theme.Color) *Label {
	t.c.bindProperty(t.n, propertyColor, propertyCallsite(), func(initial bool) {
		next := value()
		if t.colSet && t.col == next {
			return
		}
		t.col, t.colSet = next, true
		if !initial {
			t.c.resolvePaintKey(t.n)
			t.c.markPaintDirty(t.n)
		}
	})
	return t
}

// BgOf sets the background color from the signals read by value.
func (b *Box) BgOf(value func() theme.Color) *Box {
	b.c.bindProperty(b.n, propertyBackground, propertyCallsite(), func(initial bool) {
		next := value()
		if b.bg == next {
			return
		}
		b.bg = next
		if !initial {
			b.c.markPaintDirty(b.n)
		}
	})
	return b
}
