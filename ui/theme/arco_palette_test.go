package theme

import (
	"encoding/json"
	"os"
	"testing"
)

func TestArcoPaletteMatchesJS(t *testing.T) {
	data, err := os.ReadFile("testdata/arco_palette.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input string
		Light []string
		Dark  []string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		for _, mode := range []struct {
			name string
			dark bool
			want []string
		}{
			{"light", false, tc.Light},
			{"dark", true, tc.Dark},
		} {
			t.Run(tc.Input+"/"+mode.name, func(t *testing.T) {
				got := arcoPalette(Hex(tc.Input), mode.dark).Shades
				if len(mode.want) != len(got) {
					t.Fatalf("fixture has %d shades, want %d", len(mode.want), len(got))
				}
				for i, want := range mode.want {
					if got[i] != Hex(want) {
						t.Errorf("shade %d = %s, want %s", i+1, HexString(got[i]), want)
					}
				}
			})
		}
	}
}
