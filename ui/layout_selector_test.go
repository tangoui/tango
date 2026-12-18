package ui

import "testing"

func TestSelectorQueryInvalidatesRetainedMeasurement(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "0")
	var selector *selector
	d := NewDriver(func(c *Context) {
		selector = newSelector(c, "selector-query")
		selector.search = true
		c.inlineBody(selector.n, func() { selector.build(nil) })
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	ed := selector.ed
	selector.st.query = "search field grew without a construction pass"
	r.c.runLayoutUpdates()
	if self, _ := ed.ln.Dirty(); !self {
		t.Fatal("changing the query left the editor's previous measurement cached")
	}
}
