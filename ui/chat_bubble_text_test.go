package ui

import (
	"bytes"
	"image"
	"strconv"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

func TestBubbleTextCacheDisplay(t *testing.T) {
	content := NewSignal("The **first** message has a [link](https://example.com) and some long words 中文.")
	plain := NewSignal("Plain text with spaces and\na second line.")
	width := NewSignal(float32(330))
	direction := NewSignal(LTR)
	th := NewSignal(theme.AntDesign())
	var activeText [2]*moreRichState
	newDriver := func(i int) *Driver {
		return NewDriver(func(c *Context) {
			if i == 1 {
				delete(c.states, bubbleTextCacheID)
			}
			ConfigProvider(c).Theme(th.Get(c)).Direction(direction.Get(c)).Body(func() {
				Column(c, func() {
					Bubble(c, ChatAssistant, content.Get(c)).NoAvatar()
					Bubble(c, ChatUser, plain.Get(c)).NoAvatar()
				}, layout.W(width.Get(c)))
			})
		}, DriverOptions{Width: 380, Height: 270})
	}
	cached, fresh := newDriver(0), newDriver(1)
	check := func(name string, changed bool, previous []byte) []byte {
		t.Helper()
		a, b := cached.Frame(), fresh.Frame()
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("%s: cached and fresh pixels differ", name)
		}
		if changed && bytes.Equal(a.Pix, previous) {
			t.Fatalf("%s: the scenario did not change any pixels", name)
		}
		return bytes.Clone(a.Pix)
	}
	previous := check("warm", false, nil)
	cache := state[bubbleTextCache](cached.r.c, bubbleTextCacheID, nil)
	key := bubbleTextKey{src: content.Peek(), imagePrefix: cached.r.c.Locale().Markdown.ImagePrefix}
	entry := cache.entries[key]
	if entry == nil || len(entry.layouts) == 0 {
		t.Fatal("Bubble did not retain a paragraph layout")
	}
	layoutBefore := entry.layouts[0]
	previous = check("repeat", false, previous)
	if cache.entries[key] != entry || entry.layouts[0] != layoutBefore {
		t.Fatal("the repeated paragraph did not reuse the cache entry")
	}
	content.Set("Changed *content* with a [link](https://example.com) and words that wrap.")
	plain.Set("Edited plain text with trailing spaces  \ncontinued")
	previous = check("edited", true, previous)
	width.Set(205)
	previous = check("narrower", true, previous)
	th.Set(theme.ElementPlus(theme.Dark()))
	previous = check("theme", true, previous)
	direction.Set(RTL)
	previous = check("rtl", true, previous)
	for _, d := range []*Driver{cached, fresh} {
		d.r.SetUIScale(1.25)
	}
	previous = check("scale", true, previous)
	previous = check("link bounds", false, previous)
	for i, d := range []*Driver{cached, fresh} {
		for id, state := range d.r.c.states {
			if _, painted := d.r.c.rects[id]; !painted {
				continue
			}
			if st, ok := state.v.(*moreRichState); ok && len(st.links) > 0 {
				activeText[i] = st
				pt := st.links[0].r.Center()
				d.Inject(input.Pointer{Kind: input.Move, Pos: geom.Pt(pt.X*1.25, pt.Y*1.25)})
				break
			}
		}
		if activeText[i] == nil {
			t.Fatal("missing link hit rectangle")
		}
	}
	previous = check("hover", true, previous)
	for i, d := range []*Driver{cached, fresh} {
		for id, state := range d.r.c.states {
			if state.v == activeText[i] {
				d.r.c.focus = id
				activeText[i].anc, activeText[i].cur = 0, 12
				break
			}
		}
	}
	check("selection", true, previous)

	before := cache.entries[bubbleTextKey{src: content.Peek(), imagePrefix: key.imagePrefix}].layouts[0]
	text.TrimFontCaches()
	check("font registry", false, nil)
	after := cache.entries[bubbleTextKey{src: content.Peek(), imagePrefix: key.imagePrefix}].layouts[0]
	if before == after {
		t.Fatal("the layout survived a font registry change")
	}
}

func TestBubbleTextCacheBound(t *testing.T) {
	var cache bubbleTextCache
	for i := range bubbleTextCacheSize + 10 {
		cache.put(bubbleTextKey{src: strconv.Itoa(i), plain: true}, nil)
	}
	if got := len(cache.entries); got != bubbleTextCacheSize {
		t.Fatalf("cache retains %d paragraphs, want %d", got, bubbleTextCacheSize)
	}
	if _, ok := cache.entries[bubbleTextKey{src: "0", plain: true}]; ok {
		t.Fatal("the oldest entry survived eviction")
	}
}

func TestBubbleTextCacheBypassesResolvedImages(t *testing.T) {
	imageSize := NewSignal(image.Pt(35, 29))
	newDriver := func(cache bool) *Driver {
		return NewDriver(func(c *Context) {
			size := imageSize.Get(c)
			load := func(string) image.Image {
				im := image.NewRGBA(image.Rectangle{Max: size})
				for i := 3; i < len(im.Pix); i += 4 {
					im.Pix[i] = 255
				}
				return im
			}
			md := Markdown(c, "Text ![example](image.png) after an inline image.").Images(load)
			if cache {
				md.textCache = state[bubbleTextCache](c, bubbleTextCacheID, nil)
			}
		}, DriverOptions{Width: 300, Height: 150})
	}
	cached, fresh := newDriver(true), newDriver(false)
	var first []byte
	for i := range 2 {
		a, b := cached.Frame(), fresh.Frame()
		if !bytes.Equal(a.Pix, b.Pix) || cached.ContentSize() != fresh.ContentSize() {
			t.Fatalf("image size %v: cached output differs", imageSize.Peek())
		}
		if i == 0 {
			first = bytes.Clone(a.Pix)
			imageSize.Set(image.Pt(85, 64))
		} else if bytes.Equal(first, a.Pix) {
			t.Fatal("the new image size did not change any pixels")
		}
	}
	cache := state[bubbleTextCache](cached.r.c, bubbleTextCacheID, nil)
	if len(cache.entries) != 0 {
		t.Fatal("a paragraph with a live image resolver entered the cache")
	}
}
