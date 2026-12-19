//go:build tango_dev

package ui

import (
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
)

func TestLayoutShadowReportsMismatch(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "1")
	t.Setenv("TANGO_PAINT_SHADOW", "0")
	var reports []string
	previous := purityReport
	purityReport = func(message string) { reports = append(reports, message) }
	t.Cleanup(func() { purityReport = previous })
	var n *node
	d := NewDriver(func(c *Context) { n = Text(c, "shadow input").n }, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	d.Frame()
	n.ln.Rect.X += 7
	d.Frame()
	if len(reports) != 1 || !strings.Contains(reports[0], "layout shadow") ||
		!strings.Contains(reports[0], "/0") || !strings.Contains(reports[0], "text") {
		t.Fatalf("expected shadow mismatch with the text path, got %v", reports)
	}
}

func TestLayoutShadowMatchesHoverStructure(t *testing.T) {
	t.Setenv("TANGO_LAYOUT_SHADOW", "1")
	var reports []string
	previous := purityReport
	purityReport = func(message string) { reports = append(reports, message) }
	t.Cleanup(func() { purityReport = previous })
	d := NewDriver(func(c *Context) {
		Tooltip(c, "hover feedback", func() { Button(c, "trigger") }).MouseEnterDelay(0).MouseLeaveDelay(0)
	}, DriverOptions{})
	r := d.Runner()
	t.Cleanup(r.Close)
	d.Frame()
	trigger, ok := d.Find("trigger")
	if !ok {
		t.Fatal("missing hover trigger")
	}
	d.Move(trigger.Center())
	d.Settle()
	if len(r.c.overlays) == 0 {
		t.Fatal("hover did not add the tooltip")
	}
	d.Move(geom.Pt(450, 350))
	d.Settle()
	if len(reports) != 0 {
		t.Fatal(reports)
	}
}
