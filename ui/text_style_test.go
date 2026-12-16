package ui

import (
	"bytes"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"testing"

	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/ui/theme"
)

func TestLabelFontFamilyAndSpacingPixels(t *testing.T) {
	for name, data := range map[string][]byte{"Style Test Sans": goregular.TTF, "Style Test Mono": gomono.TTF} {
		if err := text.RegisterFont(name, data); err != nil {
			t.Fatal(err)
		}
	}
	family := NewSignal[string](*new(string))
	spacing := NewSignal[float32](*new(float32))
	d := NewDriver(func(c *Context) {
		Text(c, "MMMM").Size(24).NoWrap().FontFamily(family.Get(c)).LetterSpacing(spacing.Get(c))
	}, DriverOptions{Width: 180, Height: 48, Scale: 2})
	capture := func() []byte {
		img := d.Frame()
		return bytes.Clone(img.Pix)
	}
	family.Set("Style Test Sans")
	sans := capture()
	family.Set("Style Test Mono")
	mono := capture()
	spacing.Set(3)
	spaced := capture()
	if bytes.Equal(sans, mono) || bytes.Equal(mono, spaced) {
		t.Fatal("font family and spacing must independently affect rendered pixels")
	}
}

func TestLabelMultipleShadowPixels(t *testing.T) {
	red, blue := theme.Color{R: 255, A: 255}, theme.Color{B: 255, A: 255}
	d := NewDriver(func(c *Context) {
		Text(c, "M").Size(28).Shadows(
			TextShadow{X: 18, Y: 5, Blur: 4, Color: red},
			TextShadow{X: 36, Y: 5, Color: blue},
		)
	}, DriverOptions{Width: 100, Height: 52, Scale: 2})
	img := d.Frame()
	var reds, blues int
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			p := img.RGBAAt(x, y)
			if int(p.R) > int(p.B)+20 && int(p.R) > int(p.G)+20 {
				reds++
			}
			if int(p.B) > int(p.R)+20 && int(p.B) > int(p.G)+20 {
				blues++
			}
		}
	}
	if reds < 30 || blues < 30 {
		t.Fatalf("expected two visible shadows, got %d red and %d blue pixels", reds, blues)
	}
}
