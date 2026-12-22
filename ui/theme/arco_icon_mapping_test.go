package theme

import (
	"testing"

	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/icon/arco"
)

func TestArcoIconMapping(t *testing.T) {
	known := make(map[*icon.Icon]bool)
	for _, glyph := range arco.All() {
		known[glyph] = true
	}
	for _, th := range []*Theme{Arco(), Arco(Dark())} {
		if th.Icons == nil || th.Icons.StrokeWidth != 0 {
			t.Fatalf("Arco style should use the generated fills: %+v", th.Icons)
		}
		for semantic, mapped := range th.Icons.Replace {
			if semantic == nil || !known[mapped] {
				t.Errorf("unregistered mapping %+v → %+v", semantic, mapped)
			}
		}
		if th.Icons.Resolve(icon.Close) == icon.Close || th.Icons.Resolve(icon.ArrowLeft) == icon.ArrowLeft {
			t.Error("missing common Arco replacements")
		}
	}
}
