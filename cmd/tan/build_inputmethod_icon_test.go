package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInputModeIconPoints(t *testing.T) {
	for _, tc := range []struct {
		file string
		w, h float64
		ok   bool
	}{
		{"../../examples/inputmethod/icons/zh.tiff", 16, 16, true},
		{"../../examples/inputmethod/icons/en.tiff", 16, 16, true},
	} {
		data, err := os.ReadFile(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		w, h, ok := iconPoints(data)
		if ok != tc.ok || w != tc.w || h != tc.h {
			t.Errorf("%s: iconPoints = %v×%v %v, want %v×%v %v", filepath.Base(tc.file), w, h, ok, tc.w, tc.h, tc.ok)
		}
	}
}

func TestIconPointsSynthetic(t *testing.T) {
	// 32×32 px at 72 dpi is 32 pt: twice the input menu's icon size.
	if w, h, ok := iconPoints(tiffHeader(32, 32, 72)); !ok || w != 32 || h != 32 {
		t.Fatalf("32px@72 TIFF = %v×%v %v", w, h, ok)
	}
	if w, _, ok := iconPoints(tiffHeader(32, 32, 144)); !ok || w != 16 {
		t.Fatalf("32px@144 TIFF = %v %v", w, ok)
	}
	if w, _, ok := iconPoints(pngHeader(32, 32, 0)); !ok || w != 32 {
		t.Fatalf("PNG without pHYs = %v %v (72 dpi assumed)", w, ok)
	}
	if w, _, ok := iconPoints(pngHeader(32, 32, 5669)); !ok || w != 16 { // 144 dpi in px/metre
		t.Fatalf("PNG 144 dpi = %v %v", w, ok)
	}
	if _, _, ok := iconPoints([]byte("%PDF-1.4")); ok {
		t.Fatal("PDF should not be measured")
	}
	if _, _, ok := iconPoints([]byte("II*\x00")); ok {
		t.Fatal("truncated TIFF should not be measured")
	}
}

// tiffHeader is a little-endian TIFF with one IFD: width, height and
// X/Y resolution in pixels per inch.
func tiffHeader(w, h, dpi uint32) []byte {
	b := []byte("II*\x00\x08\x00\x00\x00")
	entries := [][3]uint32{{256, 4, w}, {257, 4, h}, {282, 5, 0}, {283, 5, 0}, {296, 3, 2}}
	ratOff := uint32(8 + 2 + 12*len(entries) + 4)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(entries)))
	for _, e := range entries {
		b = binary.LittleEndian.AppendUint16(b, uint16(e[0]))
		b = binary.LittleEndian.AppendUint16(b, uint16(e[1]))
		b = binary.LittleEndian.AppendUint32(b, 1)
		v := e[2]
		if e[1] == 5 {
			v = ratOff
		}
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, dpi)
	b = binary.LittleEndian.AppendUint32(b, 1)
	return b
}

// pngHeader is a PNG signature, IHDR and (when ppm > 0) a pHYs chunk in
// pixels per metre. CRCs are not checked by iconPoints.
func pngHeader(w, h, ppm uint32) []byte {
	b := []byte("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, body []byte) {
		b = binary.BigEndian.AppendUint32(b, uint32(len(body)))
		b = append(b, kind...)
		b = append(b, body...)
		b = append(b, 0, 0, 0, 0)
	}
	ihdr := binary.BigEndian.AppendUint32(nil, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	chunk("IHDR", append(ihdr, 8, 6, 0, 0, 0))
	if ppm > 0 {
		phys := binary.BigEndian.AppendUint32(nil, ppm)
		phys = binary.BigEndian.AppendUint32(phys, ppm)
		chunk("pHYs", append(phys, 1))
	}
	chunk("IEND", nil)
	return b
}

func TestInputModeIconWarning(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.tiff")
	os.WriteFile(big, tiffHeader(32, 32, 72), 0o644)
	if msg := inputModeIconWarning(big); !strings.Contains(msg, "32×32 pt") || !strings.Contains(msg, "16 pt") {
		t.Fatalf("warning for 32 pt icon = %q", msg)
	}
	good := filepath.Join(dir, "good.tiff")
	os.WriteFile(good, tiffHeader(32, 32, 144), 0o644)
	if msg := inputModeIconWarning(good); msg != "" {
		t.Fatalf("warning for 16 pt icon = %q", msg)
	}
	if msg := inputModeIconWarning(filepath.Join(dir, "missing.tiff")); msg != "" {
		t.Fatalf("warning for a missing file = %q", msg)
	}
}
