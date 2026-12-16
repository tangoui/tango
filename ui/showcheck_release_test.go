//go:build !tango_dev

package ui

import "testing"

func TestShowCheckOffInRelease(t *testing.T) {
	old := showReport
	showReport = func(kind, site string) { t.Errorf("release build reported %s at %s", kind, site) }
	defer func() { showReport = old }()
	tab := NewSignal[string]("a")
	d := NewDriver(func(c *Context) { Tabs(c, tab, []TabItem{{Key: "a", Label: "A"}}) }, DriverOptions{})
	d.Frame()
}
