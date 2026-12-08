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

func TestBubbleListVersionedDuplicateAnchorAndHeight(t *testing.T) {
	keys := []string{"first", "same", "between", "same", "tail", "last"}
	heights := []float32{44, 60, 44, 60, 44, 44}
	var list *BubbleListW
	var ids []ID
	version, calls := 0, 0
	d := NewDriver(func(c *Context) {
		ids = ids[:0]
		list = BubbleList(c, len(keys), func(i int) string {
			calls++
			return keys[i]
		}, func(i int) {
			ids = append(ids, Div(c, layout.H(heights[i])).ID())
		}, layout.H(100)).DataVersion(version).NoAutoScroll()
	}, DriverOptions{Width: 320, Height: 100})
	d.Settle()
	if ids[1] == ids[3] {
		t.Fatal("duplicate message keys shared a widget ID")
	}

	// Anchor the second occurrence and deliberately change a row above it.
	list.sb.ScrollTo(0, 188)
	d.Settle()
	if st := list.st; st.anchorIdx != 3 || st.anchorKey != "same" {
		t.Fatalf("anchor = %d / %s, want the second occurrence", st.anchorIdx, st.anchorKey)
	}
	before, ok := d.r.c.RectOf(ids[3])
	if !ok {
		t.Fatal("duplicate anchor has no rect")
	}
	calls = 0
	heights[2] += 23
	d.Frame()  // lay out the changed row
	d.Settle() // write back the measurement
	after, _ := d.r.c.RectOf(ids[3])
	if calls != 0 || after.Y != before.Y || list.st.h["between"] != heights[2]+8 {
		t.Fatalf("measurement moved anchor or read keys: y %g → %g, measured %g, key calls %d",
			before.Y, after.Y, list.st.h["between"], calls)
	}

	// A same-count version refresh retains the duplicate's exact index
	// when that occurrence is still there.
	keys[0], keys[2] = keys[2], keys[0]
	heights[0], heights[2] = heights[2], heights[0]
	version++
	d.Settle()
	if calls != len(keys) || list.st.anchorIdx != 3 {
		t.Fatalf("version refresh read %d keys, anchor index %d", calls, list.st.anchorIdx)
	}
}

func TestBubbleListPositionIndex(t *testing.T) {
	var positions blPositions
	for _, heights := range [][]float32{nil, {-1}, {0, 12.5, -1, 7, -1, 0, 4, 1, -1}} {
		positions.reset(heights)
		check := func() {
			t.Helper()
			for _, estimate := range []float64{0, 7.25, 80} {
				tops := make([]float64, len(heights)+1)
				for i, h := range heights {
					if h < 0 {
						tops[i+1] = tops[i] + estimate
					} else {
						tops[i+1] = tops[i] + float64(h)
					}
				}
				for i, top := range tops {
					if got := positions.height(i, estimate); got != top {
						t.Fatalf("height(%d) = %g, want %g at estimate %g", i, got, top, estimate)
					}
					for _, y := range []float64{top - 0.25, top, top + 0.25} {
						for _, n := range []int{len(heights), len(tops)} {
							got, want := positions.upper(n, y, estimate), upperIndex(tops[:n], y)
							if got != want {
								t.Fatalf("upper(%d, %g) = %d, want %d at estimate %g", n, y, got, want, estimate)
							}
						}
					}
				}
			}
		}
		check()
		for i, old := range heights {
			heights[i] = float32(i) * 1.5
			positions.measure(i, old, heights[i])
			check()
		}
	}
}
