package ui

import "testing"

func compRetainContent(c *Context, content *Signal[bool]) {
	Scope(c, "content", func() {
		Text(c, "first")
		if content.Get(c) {
			Text(c, "new")
		}
	})
}

// A retained Comp replays a dirty child scope while the enclosing closure
// scope is rebuilding and later siblings are not yet appended. The child's
// commit must not resize ancestors that are still building.
func TestCompRetainDuringParentRebuild(t *testing.T) {
	parent := NewSignal(false)
	content := NewSignal(false)
	d := NewDriver(func(c *Context) {
		Column(c, func() {
			if parent.Get(c) {
				Text(c, "lead")
			}
			Comp(c, compRetainContent, content)
			Text(c, "later sibling")
		})
	}, DriverOptions{Width: 300, Height: 200, Accessibility: true})
	defer d.Runner().Close()
	d.Frame()

	steps := []struct{ parent, content bool }{
		{true, true}, {true, false}, {false, true}, {false, false}, {true, true},
	}
	for i, step := range steps {
		parent.Set(step.parent)
		content.Set(step.content)
		d.Frame()
		want := map[string]bool{"lead": step.parent, "first": true, "new": step.content, "later sibling": true}
		var prevY float32 = -1
		for _, label := range []string{"lead", "first", "new", "later sibling"} {
			r, ok := findText(d, label)
			if ok != want[label] {
				t.Fatalf("step %d: %q present=%v, want %v", i, label, ok, want[label])
			}
			if ok {
				if r.Y <= prevY {
					t.Fatalf("step %d: %q at y=%v not below previous %v", i, label, r.Y, prevY)
				}
				prevY = r.Y
			}
		}
	}
}
