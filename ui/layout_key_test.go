package ui

import "testing"

func TestKeyedInsertionKeepsLayoutNodes(t *testing.T) {
	insert := NewSignal(false)
	var before, after *node
	d := NewDriver(func(c *Context) {
		Scope(c, "rows", func() {
			if insert.Get(c) {
				Key(c, "added", func() { Div(c) })
			}
			Key(c, "existing", func() { after = Div(c).n })
		})
	}, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	before = after
	insert.Set(true)
	d.Frame()
	if after != before {
		t.Fatal("an inserted keyed sibling replaced the existing layout node")
	}
}
