//go:build tango_dev

package ui

import (
	"strings"
	"testing"
)

func TestShowCheckReportsUnshownBuilders(t *testing.T) {
	type report struct{ kind, site string }
	var got []report
	old := showReport
	showReport = func(kind, site string) { got = append(got, report{kind, site}) }
	defer func() { showReport = old }()

	tab := NewSignal("a")
	items := []TabItem{{Key: "a", Label: "A"}}
	d := NewDriver(func(c *Context) {
		Tabs(c, tab, items)                 // never shown
		Tabs(c, tab, items).Show()          // shown
		Result(c, "success", "t").Body(nil) // Body also finishes the chain
		ProStatistic(c, "s")                // wrapper never shown
		ProStatistic(c, "s").Show()
	}, DriverOptions{})
	d.Frame()
	d.Frame() // each call site is reported once

	if len(got) != 2 {
		t.Fatalf("reports = %+v, want the unshown Tabs and ProStatistic once each", got)
	}
	for i, kind := range []string{"TabsW", "StatisticCardW"} {
		if got[i].kind != kind || !strings.Contains(got[i].site, "showcheck_test.go:") {
			t.Errorf("report %d = %+v, want %s at showcheck_test.go", i, got[i], kind)
		}
	}
}
