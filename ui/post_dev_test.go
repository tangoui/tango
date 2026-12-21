//go:build tango_dev

package ui

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestPostDevDiagnostic(t *testing.T) {
	var messages bytes.Buffer
	output := log.Writer()
	log.SetOutput(&messages)
	t.Cleanup(func() { log.SetOutput(output) })
	value := NewSignal(0)
	d := NewDriver(func(c *Context) { _ = value.Get(c) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	r := d.Runner()
	for range 2 {
		r.Post(func() {})
		d.Frame()
	}
	r.Post(func() { value.Set(1) })
	d.Frame()
	r.Post(r.Invalidate)
	d.Frame()
	if got := strings.Count(messages.String(), "Runner.Post"); got != 1 ||
		!strings.Contains(messages.String(), "use signals") {
		t.Fatalf("want one Post diagnostic with a signal hint, got %q", messages.String())
	}
}
