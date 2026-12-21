package ui

import "testing"

func TestCarouselNextLeavesPageScopeClean(t *testing.T) {
	current := NewSignal(0)
	d := driver(func(c *Context) {
		Text(c, "Sibling")
		Carousel(c, 3, func(int) { Text(c, "Slide") }).Current(current).Arrows("always").Show()
	})
	defer d.Runner().Close()
	d.Frame()
	d.Frame()
	root := d.r.c.rootScope
	before := root.runs
	if err := d.ClickLabel("下一张"); err != nil {
		t.Fatal(err)
	}
	if got := current.Peek(); got != 1 {
		t.Fatalf("active slide = %d, want 1", got)
	}
	if runs := root.runs - before; runs != 0 {
		t.Errorf("advancing the carousel ran the page scope %d times, want 0", runs)
	}
}
