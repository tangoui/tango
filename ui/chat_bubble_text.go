package ui

import (
	"strings"

	"github.com/tangoui/tango/ui/internal/fontrevision"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

const (
	bubbleTextCacheSize = 128
	bubbleTextMaxBytes  = 512
)

var bubbleTextCacheID = hashID("bubble-text-cache")

type bubbleTextKey struct {
	src, imagePrefix string
	base             Span
	plain            bool
}

// A window shares short paragraphs across bubbles, including rows rebuilt
// after scrolling. FIFO keeps retention bounded even for all-unique messages.
type bubbleTextCache struct {
	entries map[bubbleTextKey]*bubbleParagraph
	order   [bubbleTextCacheSize]*bubbleParagraph
	next    int
}

func (c *bubbleTextCache) put(key bubbleTextKey, spans []Span) *bubbleParagraph {
	if c.entries == nil {
		c.entries = make(map[bubbleTextKey]*bubbleParagraph)
	}
	if len(c.entries) == len(c.order) {
		delete(c.entries, c.order[c.next].key)
	}
	p := &bubbleParagraph{key: key, spans: spans, label: PlainText(spans)}
	c.entries[key] = p
	c.order[c.next] = p
	c.next = (c.next + 1) % len(c.order)
	return p
}

type bubbleParagraph struct {
	key     bubbleTextKey
	spans   []Span
	label   string
	env     bubbleLayoutEnv
	layouts []*moreRichLayout
}

type bubbleLayoutEnv struct {
	theme             *theme.Theme
	font              text.Style
	lang              string
	fontRevision      uint64
	lineHeight, scale float32
	strong            int
	pre, rtl          bool
}

func (w *RichTextW) bubbleLayouts() *[]*moreRichLayout {
	env := bubbleLayoutEnv{
		theme:        w.c.Theme,
		font:         w.c.style(w.baseSize(), text.Regular),
		lang:         text.DefaultLang(),
		fontRevision: fontrevision.Current(),
		lineHeight:   w.lineH,
		scale:        w.c.PixelScale(),
		strong:       w.c.Theme.FontWeightStrong,
		pre:          w.pre,
		rtl:          w.c.IsRTL(),
	}
	// Bubble and Markdown inline spans inherit the paragraph's font size.
	// Inline code uses a smaller face with the surrounding line height.
	p := w.paragraph
	if p.env != env {
		p.env = env
		clear(p.layouts)
		p.layouts = p.layouts[:0]
	}
	return &p.layouts
}

func (c *bubbleTextCache) plain(ctx *Context, src string) *RichTextW {
	key := bubbleTextKey{src: src, plain: true}
	p := c.entries[key]
	if p == nil {
		key.src = strings.Clone(src)
		p = c.put(key, []Span{{Text: key.src}})
	}
	return p.rich(ctx)
}

func (p *bubbleParagraph) rich(c *Context) *RichTextW {
	w := newRichText(c, p.label, p.spans)
	w.paragraph = p
	return w
}
