package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

// inputModeIconPoints is the size macOS draws input mode icons at in the
// input menu. A larger icon is laid out out of line with the system's own.
const inputModeIconPoints = 16

// iconPoints reports the size in points of a TIFF (first image) or PNG,
// from its pixel size and resolution (72 dpi when none is recorded). ok is
// false for other formats (PDF is vector and always fits) and for data it
// cannot read.
func iconPoints(data []byte) (w, h float64, ok bool) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return pngPoints(data)
	case bytes.HasPrefix(data, []byte("II*\x00")):
		return tiffPoints(data, binary.LittleEndian)
	case bytes.HasPrefix(data, []byte("MM\x00*")):
		return tiffPoints(data, binary.BigEndian)
	}
	return 0, 0, false
}

func pngPoints(data []byte) (w, h float64, ok bool) {
	pos, dpiX, dpiY := 8, 72.0, 72.0
	var pw, ph uint32
	for pos+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos:]))
		kind := string(data[pos+4 : pos+8])
		body := pos + 8
		if n < 0 || body+n > len(data) {
			return 0, 0, false
		}
		switch kind {
		case "IHDR":
			if n < 8 {
				return 0, 0, false
			}
			pw, ph = binary.BigEndian.Uint32(data[body:]), binary.BigEndian.Uint32(data[body+4:])
		case "pHYs":
			if n >= 9 && data[body+8] == 1 { // unit: metre
				dpiX = float64(binary.BigEndian.Uint32(data[body:])) * 0.0254
				dpiY = float64(binary.BigEndian.Uint32(data[body+4:])) * 0.0254
			}
		case "IDAT", "IEND":
			pos = len(data)
			continue
		}
		pos = body + n + 4
	}
	if pw == 0 || ph == 0 || dpiX <= 0 || dpiY <= 0 {
		return 0, 0, false
	}
	return round2(float64(pw) * 72 / dpiX), round2(float64(ph) * 72 / dpiY), true
}

func tiffPoints(data []byte, order binary.ByteOrder) (w, h float64, ok bool) {
	if len(data) < 8 {
		return 0, 0, false
	}
	ifd := int(order.Uint32(data[4:]))
	if ifd+2 > len(data) {
		return 0, 0, false
	}
	count := int(order.Uint16(data[ifd:]))
	var pw, ph float64
	dpiX, dpiY, unit := 72.0, 72.0, 2
	rational := func(off int) float64 {
		if off+8 > len(data) {
			return 0
		}
		num, den := order.Uint32(data[off:]), order.Uint32(data[off+4:])
		if den == 0 {
			return 0
		}
		return float64(num) / float64(den)
	}
	for i := range count {
		e := ifd + 2 + 12*i
		if e+12 > len(data) {
			return 0, 0, false
		}
		tag, typ := order.Uint16(data[e:]), order.Uint16(data[e+2:])
		value := func() float64 {
			if typ == 3 { // SHORT
				return float64(order.Uint16(data[e+8:]))
			}
			return float64(order.Uint32(data[e+8:]))
		}
		switch tag {
		case 256:
			pw = value()
		case 257:
			ph = value()
		case 282:
			dpiX = rational(int(order.Uint32(data[e+8:])))
		case 283:
			dpiY = rational(int(order.Uint32(data[e+8:])))
		case 296:
			unit = int(value())
		}
	}
	if unit == 3 { // centimetre
		dpiX, dpiY = dpiX*2.54, dpiY*2.54
	}
	if pw == 0 || ph == 0 || dpiX <= 0 || dpiY <= 0 {
		return 0, 0, false
	}
	return round2(pw * 72 / dpiX), round2(ph * 72 / dpiY), true
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// inputModeIconWarning explains why the icon at path will look wrong in the
// input menu, or returns "" when it is fine or cannot be measured.
func inputModeIconWarning(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	w, h, ok := iconPoints(data)
	if !ok || (w == inputModeIconPoints && h == inputModeIconPoints) {
		return ""
	}
	return fmt.Sprintf("is %g×%g pt; the input menu draws %d×%d pt icons and lays larger ones out of line. "+
		"Use a 16 pt PDF, or a TIFF with 16 px (72 dpi) and 32 px (144 dpi) images", w, h, inputModeIconPoints, inputModeIconPoints)
}
