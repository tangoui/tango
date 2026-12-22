package theme

import "math"

// arcoPalette ports @arco-design/color 0.4.0 (MIT, see ARCO-PALETTE-LICENSE).
// Shades stores Arco's 1–10 scale. The base, hover and pressed shades are
// 6, 5 and 7, as in the Arco button and link tokens. The first four
// shades map to the two tinted fills and the two tinted borders.
func arcoPalette(c Color, dark bool) Palette {
	shades := arcoLightShades(c)
	if dark {
		shades = arcoDarkShades(c, shades)
	}
	return Palette{
		Base: shades[5], Hover: shades[4], Active: shades[6],
		Bg: shades[0], BgHover: shades[1], Border: shades[2], BorderHover: shades[3],
		TextHover: shades[4], Text: shades[5], TextActive: shades[6],
		Shades: shades,
	}
}

func arcoLightShades(c Color) [10]Color {
	const minSaturation, minValue = 9, 30
	h, s, v := arcoHSV(c)
	hueStep := 2.0
	if h >= 60 && h <= 240 {
		hueStep = -2
	}
	var shades [10]Color
	for i := 1; i <= 5; i++ {
		step := float64(i)
		shades[5-i] = arcoRGB(
			math.Round(arcoHue(h+hueStep*step)),
			s-math.Max(0, s-minSaturation)/5*step,
			v+(100-v)/5*step,
		)
	}
	c.A = 255
	shades[5] = c
	for i := 1; i <= 4; i++ {
		step := float64(i)
		shades[5+i] = arcoRGB(
			math.Round(arcoHue(h-hueStep*step)),
			s+(100-s)/4*step,
			v-math.Max(0, v-minValue)/4*step,
		)
	}
	return shades
}

func arcoDarkShades(c Color, light [10]Color) [10]Color {
	h, s, _ := arcoHSV(c)
	saturationDrop := 15.0
	if h >= 50 && h < 191 {
		saturationDrop = 20
	}
	base := math.Max(0, s-saturationDrop)
	lowStep := math.Ceil((100 - base) / 5)
	highStep := math.Ceil((base - 9) / 4)
	var shades [10]Color
	for i := range shades {
		h, _, v := arcoHSV(light[9-i])
		s := base
		if i < 5 {
			s += float64(5-i) * lowStep
		} else {
			s -= float64(i-5) * highStep
		}
		shades[i] = arcoRGB(h, s, v)
	}
	return shades
}

// The JS package reads hue via color's HSL conversion and reads saturation
// and value via HSV. Keep the source's arithmetic at hue and RGB rounding
// boundaries. Saturation and value are percentages.
func arcoHSV(c Color) (hue, saturation, value float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	value = hi * 100
	d := hi - lo
	if d == 0 {
		return 0, 0, value
	}
	switch hi {
	case r:
		hue = (g - b) / d
	case g:
		hue = 2 + (b-r)/d
	default:
		hue = 4 + (r-g)/d
	}
	hue *= 60
	if hue < 0 {
		hue += 360
	}
	return arcoHue(hue), d / hi * 100, value
}

func arcoHue(h float64) float64 {
	return math.Mod(math.Mod(h, 360)+360, 360)
}

func arcoRGB(h, s, v float64) Color {
	h = arcoHue(h) / 60
	s = math.Max(0, math.Min(100, s)) / 100
	v = v / 100 * 255
	sector := math.Floor(h)
	f := h - sector
	p := v * (1 - s)
	q := v * (1 - float64(s*f))
	t := v * (1 - float64(s*(1-f)))
	rgb := [6][3]float64{{v, t, p}, {q, v, p}, {p, v, t}, {p, q, v}, {t, p, v}, {v, p, q}}
	channels := rgb[int(sector)]
	return Color{R: uint8(math.Round(channels[0])), G: uint8(math.Round(channels[1])), B: uint8(math.Round(channels[2])), A: 255}
}
