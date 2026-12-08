package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

// BubbleList with DataVersion draws and scrolls exactly like the uncached
// list through streaming, scrolling, appending, prepending and growing a
// message, while a steady frame no longer reads every key.
func TestBubbleListDataVersion(t *testing.T) {
	type fixture struct {
		d       *Driver
		h       *blHarness
		version int
		keyCall int
	}
	makeFixture := func(versioned bool) *fixture {
		f := &fixture{h: blMessages(300)}
		f.d = NewDriver(func(c *Context) {
			h := f.h
			h.list = BubbleList(c, len(h.keys), func(i int) string { f.keyCall++; return h.keys[i] }, func(i int) {
				Bubble(c, ChatAssistant, h.texts[h.keys[i]]).Plain().NoAvatar()
			}, layout.H(400))
			if versioned {
				h.list.DataVersion(f.version)
			}
		}, DriverOptions{Width: 500, Height: 400, Accessibility: true})
		return f
	}
	plain, cached := makeFixture(false), makeFixture(true)
	snap := func(f *fixture) string {
		first, end := f.h.list.Range()
		_, off := f.h.list.sb.Offset()
		return componentFrame(f.d, first, end, off, f.h.list.Following(), f.h.list.TopReached())
	}
	step := func(name string, act func(*fixture)) {
		t.Helper()
		act(plain)
		act(cached)
		if a, b := snap(plain), snap(cached); a != b {
			t.Fatalf("%s\nplain:  %s\ncached: %s", name, a, b)
		}
	}
	step("initial", func(f *fixture) { f.d.Settle() })
	step("append", func(f *fixture) {
		f.h.keys = append(f.h.keys, "new")
		f.h.texts["new"] = "fresh\nreply"
		f.version++
		f.d.Settle()
	})
	for i := range 6 {
		step(fmt.Sprintf("scroll up %d", i), func(f *fixture) { f.d.Scroll(geom.Pt(250, 200), -700); f.d.Settle() })
	}
	step("grow message in view", func(f *fixture) {
		first, end := f.h.list.Range()
		k := f.h.keys[(first+end)/2]
		f.h.texts[k] += strings.Repeat("\nmore", 5)
		f.d.Settle()
	})
	step("prepend", func(f *fixture) {
		var older []string
		for i := range 15 {
			k := fmt.Sprintf("old%d", i)
			older = append(older, k)
			f.h.texts[k] = "older " + k
		}
		f.h.keys = append(older, f.h.keys...)
		f.version++
		f.d.Settle()
		f.d.Settle()
	})
	for range 40 {
		step("to top", func(f *fixture) { f.d.Scroll(geom.Pt(250, 200), -2000) })
	}
	step("settle at top", func(f *fixture) { f.d.Settle() })
	step("replace same count", func(f *fixture) {
		f.h.keys = append([]string(nil), f.h.keys...)
		f.h.keys[0], f.h.keys[1] = f.h.keys[1], f.h.keys[0]
		f.version++
		f.d.Settle()
	})

	// A steady frame: the uncached list reads every key, the cached one none.
	plain.keyCall, cached.keyCall = 0, 0
	plain.d.r.Invalidate()
	plain.d.Frame()
	cached.d.r.Invalidate()
	cached.d.Frame()
	if n := len(plain.h.keys); plain.keyCall < n || cached.keyCall != 0 {
		t.Fatalf("key calls on a steady frame: plain %d, cached %d (n = %d)", plain.keyCall, cached.keyCall, n)
	}
}

// Items draws like Body with the same avatars, closed and with the "+k"
// popover open, but builds only the shown avatars while it is closed.
func TestAvatarGroupItems(t *testing.T) {
	labels := []string{"A", "B", "C", "D", "E", "F"}
	for _, tc := range []struct {
		name string
		max  int
	}{{"folded", 2}, {"no max", 0}, {"max above count", 9}} {
		t.Run(tc.name, func(t *testing.T) {
			built := 0
			mk := func(items bool) *Driver {
				return NewDriver(func(c *Context) {
					g := AvatarGroup(c).Max(tc.max)
					avatar := func(i int) {
						built++
						Avatar(c, labels[i]).A11yLabel("avatar " + labels[i])
					}
					if items {
						g.Items(len(labels), avatar)
					} else {
						g.Body(func() {
							for i := range labels {
								avatar(i)
							}
						})
					}
					Text(c, "after")
				}, DriverOptions{Width: 400, Height: 300, Accessibility: true})
			}
			body, items := mk(false), mk(true)
			body.Settle()
			items.Settle()
			want := len(labels)
			if tc.max > 0 && tc.max < len(labels) {
				want = tc.max
			}
			built = 0
			items.r.Invalidate()
			items.Frame()
			if built != want {
				t.Fatalf("Items built %d avatars in a frame, want %d", built, want)
			}
			if a, b := componentFrame(body), componentFrame(items); a != b {
				t.Fatalf("closed\nbody:  %s\nitems: %s", a, b)
			}
			if tc.max <= 0 || tc.max >= len(labels) {
				return
			}
			more := fmt.Sprintf("+%d", len(labels)-tc.max)
			for _, d := range []*Driver{body, items} {
				r, ok := d.FindText(more)
				if !ok {
					t.Fatalf("%s avatar missing", more)
				}
				d.Move(r.Center())
				d.Settle()
			}
			if _, ok := items.FindText("F"); !ok {
				t.Fatal("open popover does not list the folded avatars")
			}
			if a, b := componentFrame(body), componentFrame(items); a != b {
				t.Fatalf("open\nbody:  %s\nitems: %s", a, b)
			}
		})
	}
}
