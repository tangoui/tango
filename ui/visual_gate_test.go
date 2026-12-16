package ui

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
)

func TestAlertCloseVisualStateDoesNotRebuild(t *testing.T) {
	for _, closeText := range []string{"", "Dismiss"} {
		t.Run(closeText, func(t *testing.T) {
			builds := 0
			d := NewDriver(func(c *Context) {
				builds++
				alert := Alert(c, "info", "Alert").Closable()
				if closeText != "" {
					alert.CloseText(closeText)
				}
				alert.Show()
			}, DriverOptions{Width: 260, Height: 100})
			defer d.r.Close()
			d.Settle()
			name := closeText
			if name == "" {
				name = d.r.c.Locale().Close
			}
			d.EnableAccessibility()
			n, ok := d.A11yFind(a11y.RoleButton, name)
			if !ok {
				t.Fatalf("missing alert close control %q", name)
			}
			rect, _ := d.r.c.RectOf(ID(n.ID))
			before := builds
			d.Move(rect.Center())
			d.Key(input.KeyTab, 0)
			if builds != before {
				t.Fatalf("alert close affordance caused %d builds", builds-before)
			}
		})
	}
}

func TestTableRowVisualDamageMatchesRebuild(t *testing.T) {
	builds := 0
	page := func(c *Context) {
		builds++
		Table(c, []TableColumn{
			{Key: "left", Title: "Left", Width: 110, Fixed: FixedLeft, Text: func(int) string { return "Pinned" }},
			{Key: "center", Title: "Center", Width: 170, Text: func(int) string { return "Body" }},
			{Key: "right", Title: "Right", Width: 100, Fixed: FixedRight, Text: func(int) string { return "End" }},
		}, 3).ScrollX(380).Show()
	}
	d := NewDriver(page, DriverOptions{Width: 320, Height: 270})
	defer d.r.Close()
	d.Settle()
	d.Frame()
	before := builds
	body, ok := d.FindText("Body")
	if !ok || body.Empty() {
		t.Fatal("missing the row's middle cell")
	}
	d.Move(body.Center())
	if builds != before {
		t.Fatalf("row hover rebuilt the page %d times", builds-before)
	}
	hovered := bytes.Clone(d.Image().Pix)
	d.r.Invalidate()
	d.Frame()
	if !bytes.Equal(hovered, d.Image().Pix) {
		t.Fatal("the hover frame differs from a full rebuild across fixed and scrolling cells")
	}
}

func TestCardHoverAndFocusPaintWithoutBuild(t *testing.T) {
	builds := 0
	d := NewDriver(func(c *Context) {
		builds++
		Card(c, "Card").Hoverable().Layout(layout.Size(120, 75)).Body(func() { Text(c, "Body") })
	}, DriverOptions{Width: 200, Height: 140})
	defer d.r.Close()
	d.Settle()
	before := builds
	d.Move(geom.Pt(60, 30))
	d.Key(input.KeyTab, 0)
	if builds != before {
		t.Fatalf("card hover or keyboard focus caused %d builds", builds-before)
	}
}

func TestInputFocusPaintKeepsNativeTextEdits(t *testing.T) {
	builds := 0
	s := NewSignal("abc")
	d := NewDriver(func(c *Context) {
		builds++
		Column(c, func() {
			Input(c, s)
			Button(c, "Next")
		})
	}, DriverOptions{Width: 240, Height: 120})
	defer d.r.Close()
	d.Settle()
	d.Key(input.KeyTab, 0)
	d.r.Invalidate()
	d.Frame()
	before := builds
	d.Key(input.KeyTab, 0)
	d.Key(input.KeyTab, input.ModShift)
	if builds != before {
		t.Fatalf("switching keyboard focus caused %d builds", builds-before)
	}
	d.Inject(input.SelectionChange{Start: 1, End: 1})
	d.Inject(input.TextInput{Text: "X"})
	d.Frame()
	if got := s.Peek(); got != "aXbc" {
		t.Fatalf("text after native selection = %q, want aXbc", got)
	}
}

func TestSelectOptionHoverAndEnter(t *testing.T) {
	builds := 0
	s := NewSignal("first")
	d := NewDriver(func(c *Context) {
		builds++
		Select(c, s, []Option{
			{Label: "First", Value: "first"},
			{Label: "Second", Value: "second"},
		})
	}, DriverOptions{Width: 280, Height: 190})
	defer d.r.Close()
	d.Settle()
	d.Key(input.KeyTab, 0)
	d.Key(input.KeyDown, 0)
	rect, ok := d.FindText("Second")
	if !ok {
		t.Fatal("dropdown option is absent")
	}
	before := builds
	d.Move(rect.Center())
	if builds != before {
		t.Fatalf("option hover caused %d builds", builds-before)
	}
	d.Key(input.KeyEnter, 0)
	if got := s.Peek(); got != "second" {
		t.Fatalf("Enter selected %q, want second", got)
	}
}
