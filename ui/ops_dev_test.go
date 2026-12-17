//go:build tango_dev

package ui

import (
	"strings"
	"testing"
)

func TestOperatorConstructedDuringBuildReported(t *testing.T) {
	var sites []string
	operatorDiagnostic = func(message string) { sites = append(sites, message) }
	defer func() { operatorDiagnostic = nil }()
	src := NewCollection(Entry[int, int]{1, 42})
	d := NewDriver(func(c *Context) {
		view := Filter(src, func(*Context, int, int) bool { return true })
		_ = view.Len(c)
	}, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	if len(sites) != 1 || !strings.Contains(sites[0], "ops_dev_test.go") {
		t.Fatalf("operator construction diagnostics = %v", sites)
	}
}
