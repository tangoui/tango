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

func TestPostExplicitFrame(t *testing.T) {
	var messages bytes.Buffer
	output := log.Writer()
	log.SetOutput(&messages)
	t.Cleanup(func() { log.SetOutput(output) })
	state := NewSignal("before")
	d := NewDriver(func(c *Context) { Text(c, state.Get(c)) }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	r := d.Runner()
	r.Post(func() {
		state.Set("after")
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	})
	if _, ok := d.FindText("after"); !ok {
		t.Fatal("posted frame did not apply state")
	}
	r.Post(func() {
		if err := r.Frame(); err != nil {
			t.Fatal(err)
		}
	})
	if strings.Contains(messages.String(), "Runner.Post") {
		t.Fatalf("completed frames must suppress Post diagnostics, got %q", messages.String())
	}
}

func TestPostDevSignalWrite(t *testing.T) {
	var messages bytes.Buffer
	output := log.Writer()
	log.SetOutput(&messages)
	t.Cleanup(func() { log.SetOutput(output) })
	d := NewDriver(func(c *Context) { Text(c, "page") }, DriverOptions{})
	defer d.Runner().Close()
	d.Frame()
	state := NewSignal(0)
	r := d.Runner()
	r.Post(func() { state.Set(1) })
	r.Post(func() { state.Set(1) })
	if state.Peek() != 1 || strings.Count(messages.String(), "Runner.Post") != 1 {
		t.Fatalf("want a diagnostic only for the unchanged write, got %q", messages.String())
	}
}
