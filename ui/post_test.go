package ui

import "testing"

func TestPostWritesSignalRebuildsReaderOnly(t *testing.T) {
	value := NewSignal("before")
	var builds [1000]int
	var rootBuilds int
	d := NewDriver(func(c *Context) {
		rootBuilds++
		for i := range builds {
			Scope(c, i, func() {
				builds[i]++
				if i == 0 {
					Text(c, value.Get(c))
				}
			})
		}
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	r := d.Runner()
	r.Post(func() { value.Set("after") })
	d.Frame()
	if r.layoutFull || rootBuilds != 1 {
		t.Errorf("Post rebuilt root: full layout=%t, root builds=%d", r.layoutFull, rootBuilds)
	}
	if builds[0] != 2 {
		t.Errorf("reader built %d times, want 2", builds[0])
	}
	for i, count := range builds[1:] {
		if count != 1 {
			t.Fatalf("unrelated scope %d built %d times, want 1", i+1, count)
		}
	}
	if _, ok := d.FindText("after"); !ok {
		t.Fatal("new value is absent after Post")
	}
}

func TestPostWakesFrame(t *testing.T) {
	label := "before"
	builds := 0
	d := NewDriver(func(c *Context) {
		builds++
		Text(c, label)
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	d.w.invalid.Store(false)
	r := d.Runner()
	r.Post(func() { label = "after" })
	if !d.w.invalid.Load() {
		t.Fatal("Post did not request a frame")
	}
	d.Frame()
	if r.layoutFull || builds != 1 {
		t.Errorf("unexpected rebuild: full layout=%t, builds=%d", r.layoutFull, builds)
	}
	if _, ok := d.FindText("before"); !ok {
		t.Error("the plain field change became visible without a rebuild")
	}
	r.Invalidate()
	d.Frame()
	if _, ok := d.FindText("after"); !ok {
		t.Error("explicit Invalidate did not show the changed label")
	}
}
