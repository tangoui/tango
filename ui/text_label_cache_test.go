package ui

import (
	"testing"

	"github.com/tangoui/tango/ui/text"
)

func TestRetainedLabelLayoutSurvivesGlobalCacheEviction(t *testing.T) {
	var label *Label
	value := "stable row label"
	size := float32(14)
	d := NewDriver(func(c *Context) { label = Text(c, value).Size(size).NoWrap() }, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	first := label.lay
	if first == nil {
		t.Fatal("first frame did not shape its label")
	}
	text.TrimCaches()
	d.Runner().Invalidate()
	d.Frame()
	if label.lay != first {
		t.Fatal("unchanged rebuilt label lost its layout after cache eviction")
	}
	size = 22
	d.Runner().Invalidate()
	d.Frame()
	if label.lay == first || label.lay.Style.Size != 22 {
		t.Fatalf("font-size change reused an obsolete layout: %v", label.lay.Style)
	}
	prior := label.lay
	value = "different text"
	d.Runner().Invalidate()
	d.Frame()
	if label.lay == prior || label.lay.Text != value {
		t.Fatalf("text change reused an obsolete layout: %q", label.lay.Text)
	}
}

func TestRetainedLabelLayoutInvalidatesFontRevision(t *testing.T) {
	var label *Label
	d := NewDriver(func(c *Context) { label = Text(c, "font revision label").NoWrap() }, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	first := label.lay
	text.TrimFontCaches()
	d.Runner().Invalidate()
	d.Frame()
	if label.lay == first {
		t.Fatal("font registry revision did not renew the retained layout")
	}
}
