package text

import (
	"flag"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

var measureFontMemory = flag.Bool("font-memory", false, "measure retained shaping heap in fresh processes")

var fontMemoryFamilies = []struct{ name, stack string }{
	{"YaHei", "Microsoft YaHei"},
	{"Segoe", "Segoe UI"},
	{"Emoji", "Segoe UI Emoji"},
	{"GoOffice", "PingFang SC, Microsoft YaHei, Segoe UI, sans-serif"},
}

var fontMemoryWeights = []Weight{Regular, Semibold, Bold}
var fontMemorySizes = []float32{12, 13, 16, 20}
var fontMemorySamples = []string{"GoOffice", "中文表格样式", "✓ → ©"}

func TestFontMemory(t *testing.T) {
	if !*measureFontMemory {
		t.Skip("set -font-memory")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range fontMemoryFamilies {
		t.Run(family.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), binary, "-test.run=^TestFontMemoryChild$", "-test.v")
			cmd.Env = append(os.Environ(), "TANGO_TEST_FONT_MEMORY_STACK="+family.stack)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("font memory child: %v\n%s", err, out)
			}
			t.Logf("%s\n%s", family.stack, out)
		})
	}
}

func TestFontMemoryChild(t *testing.T) {
	stack := os.Getenv("TANGO_TEST_FONT_MEMORY_STACK")
	if stack == "" {
		t.Skip("font memory child process")
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for _, weight := range fontMemoryWeights {
		faces := map[*Face]bool{}
		for _, size := range fontMemorySizes {
			for i, sample := range fontMemorySamples {
				start := time.Now()
				l := Shape(sample, Style{FontFamily: stack, Weight: weight, Size: size}, Options{NoWrap: true})
				if size == fontMemorySizes[0] {
					t.Logf("weight=%d sample=%d first_shape_us=%.1f", weight, i, float64(time.Since(start))/float64(time.Microsecond))
				}
				for _, g := range l.Glyphs {
					if f, ok := g.Src.(*Face); ok {
						faces[f] = true
					}
				}
			}
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		delta := float64(int64(after.HeapAlloc)-int64(before.HeapAlloc)) / (1 << 20)
		t.Logf("weight=%d sizes=%d heap_delta=%.2f MiB", weight, len(fontMemorySizes), delta)
		for f := range faces {
			t.Logf("  face=%s weight=%d italic=%t", f.Family, f.Weight, f.Italic)
		}
	}
}
