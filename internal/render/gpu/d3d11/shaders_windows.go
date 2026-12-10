//go:build windows && (amd64 || arm64)

package d3d11

import _ "embed"

// Regenerate on Windows with the system compiler, or use xtest with
// -write-dxbc=xtest and copy the returned artifacts into dxbc/.
//go:generate go test -run ^TestGenerateDXBC$ -count=1 -args -write-dxbc=dxbc

//go:embed dxbc/quad_vs_4_0.dxbc
var quadVS4 []byte

//go:embed dxbc/quad_ps_4_0.dxbc
var quadPS4 []byte

//go:embed dxbc/quad_vs_5_0.dxbc
var quadVS5 []byte

//go:embed dxbc/quad_ps_5_0.dxbc
var quadPS5 []byte

//go:embed dxbc/present_vs_4_0.dxbc
var presentVS4 []byte

//go:embed dxbc/present_ps_4_0.dxbc
var presentPS4 []byte

//go:embed dxbc/present_vs_5_0.dxbc
var presentVS5 []byte

//go:embed dxbc/present_ps_5_0.dxbc
var presentPS5 []byte

func quadShaders(featureLevel uint32) (vs, ps []byte) {
	if featureLevel >= featureLevel11_0 {
		return quadVS5, quadPS5
	}
	return quadVS4, quadPS4
}

func presentShaders(featureLevel uint32) (vs, ps []byte) {
	if featureLevel >= featureLevel11_0 {
		return presentVS5, presentPS5
	}
	return presentVS4, presentPS4
}
