//go:build windows && (amd64 || arm64)

package d3d11

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/internal/render/gpu/gen"
)

var writeDXBC = flag.String("write-dxbc", "", "output directory for compiled embedded shaders")

var verifyDXBC = flag.Bool("verify-dxbc", false, "compare all embedded shaders with the local compiler output")

//go:embed dxbc/sources.sha256
var shaderSourceHashes string

func sourceHashes() string {
	return fmt.Sprintf("%x  quad.hlsl\n%x  present.hlsl\n", sha256.Sum256([]byte(gen.QuadHLSL)), sha256.Sum256([]byte(presentHLSL)))
}

func TestEmbeddedDXBCSources(t *testing.T) {
	if *writeDXBC == "" && sourceHashes() != shaderSourceHashes {
		t.Fatal("HLSL changed: regenerate the embedded bytecode (see shaders_windows.go)")
	}
}

func TestGenerateDXBC(t *testing.T) {
	if *writeDXBC == "" && !*verifyDXBC {
		t.Skip("pass -write-dxbc to regenerate")
	}
	dir := *writeDXBC
	if dir == "xtest" {
		dir = os.Getenv("XTEST_ARTIFACT_DIR")
		if dir == "" {
			t.Fatal("XTEST_ARTIFACT_DIR is unset")
		}
	}
	for _, level := range []uint32{featureLevel10_0, featureLevel11_0} {
		vs, ps := shaderProfiles(level)
		quadVS, quadPS := quadShaders(level)
		presentVS, presentPS := presentShaders(level)
		for _, shader := range []struct {
			name, source, entry, target string
			embedded                    []byte
		}{
			{"quad", gen.QuadHLSL, gen.QuadVSEntry, vs, quadVS},
			{"quad", gen.QuadHLSL, gen.QuadPSEntry, ps, quadPS},
			{"present", presentHLSL, "present_vs", vs, presentVS},
			{"present", presentHLSL, "present_ps", ps, presentPS},
		} {
			blob, err := compileShader(shader.source, shader.entry, shader.target)
			if err != nil {
				t.Fatal(err)
			}
			name := shader.name + "_" + shader.target + ".dxbc"
			if *verifyDXBC && !bytes.Equal(blob, shader.embedded) {
				t.Errorf("%s differs from the local compiler output", name)
			}
			if dir != "" {
				if err := os.WriteFile(filepath.Join(dir, name), blob, 0644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "sources.sha256"), []byte(sourceHashes()), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

// presentHLSL is the copy pass. It is Direct3D-specific (not generated
// from internal/render/gpu/shaders): a full-screen triangle and a texel load, valid for
// shader model 4.0 and 5.0.
const presentHLSL = `Texture2D<float4> src : register(t0);

float4 present_vs(uint vid : SV_VertexID) : SV_Position {
	float2 p = float2(float((vid << 1) & 2), float(vid & 2)); // (0,0) (2,0) (0,2)
	return float4(p * 2.0 - 1.0, 0.0, 1.0);
}

float4 present_ps(float4 pos : SV_Position) : SV_Target {
	uint w, h;
	src.GetDimensions(w, h);
	uint2 q = min(uint2(pos.xy), uint2(w - 1, h - 1));
	return src.Load(int3(q, 0));
}
`
