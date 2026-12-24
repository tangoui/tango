//go:build tango_dev

package ui

import (
	"fmt"
	"strings"
	"testing"
)

func TestPropertyBindingReportsWidgetConstructionSite(t *testing.T) {
	d := NewDriver(func(c *Context) {
		TextOf(c, func() string {
			Text(c, "invalid child")
			return "value"
		})
	}, DriverOptions{})
	t.Cleanup(d.Runner().Close)
	defer func() {
		message := fmt.Sprint(recover())
		if !strings.Contains(message, "property_binding_dev_test.go:") ||
			!strings.Contains(message, "created a widget") {
			t.Errorf("unexpected property purity diagnostic: %s", message)
		}
	}()
	d.Frame()
}
