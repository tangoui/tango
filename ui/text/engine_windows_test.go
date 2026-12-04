//go:build windows && amd64

package text

import "testing"

func TestDirectWriteParsesOnlySelectedFace(t *testing.T) {
	engine := openDirectWrite()
	if engine == nil {
		t.Skip("DirectWrite unavailable")
	}
	family := &family{load: func() []*Face { return engine.load("Segoe UI") }}
	family.ensure()
	if len(family.faces) < 2 {
		t.Skip("requires multiple Segoe UI faces")
	}
	face, _ := family.pick(Regular, false)
	if face == nil || !face.hasRune('A') || !face.SystemRasterized() {
		t.Fatal("selected face could not shape and rasterize")
	}
	for _, other := range family.faces {
		if other != face && other.face != nil {
			t.Errorf("unselected face was parsed: weight=%d italic=%v", other.Weight, other.Italic)
		}
	}
}
