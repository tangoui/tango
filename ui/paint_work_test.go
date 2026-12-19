package ui

import (
	"runtime"
	"testing"
)

func TestPaintAndDamageWorkDoesNotGrow(t *testing.T) {
	type measure struct {
		bytes, copied, scanned uint64
	}
	const repeats = 32
	for _, operation := range []string{"EditText", "HoverButton"} {
		t.Run(operation, func(t *testing.T) {
			var smallest, largest measure
			for i, size := range []int{1000, 10000, 100000} {
				f := newPaintFrameRig(t, size)
				for j := range 8 {
					f.step(t, operation, j%2 == 0)
				}
				var result measure
				var before uint64
				var mem runtime.MemStats
				f.r.observePaintWork = func(start bool) {
					runtime.ReadMemStats(&mem)
					if start {
						before = mem.TotalAlloc
					} else {
						result.bytes += mem.TotalAlloc - before
					}
				}
				for j := range repeats {
					f.step(t, operation, j%2 == 0)
					result.copied += uint64(f.r.paintBuffer.copiedCommands + f.r.c.paintSubtrees.copiedCommands)
					result.scanned += uint64(f.r.c.fp.scannedCommands)
				}
				f.r.observePaintWork = nil
				f.r.Close()
				if i == 0 {
					smallest, largest = result, result
				}
				smallest.bytes, largest.bytes = min(smallest.bytes, result.bytes), max(largest.bytes, result.bytes)
				smallest.copied, largest.copied = min(smallest.copied, result.copied), max(largest.copied, result.copied)
				smallest.scanned, largest.scanned = min(smallest.scanned, result.scanned), max(largest.scanned, result.scanned)
				t.Logf("size=%d frames=%d bytes=%d commands_copied=%d commands_scanned=%d", size, repeats, result.bytes, result.copied, result.scanned)
			}
			if largest.bytes*100 > smallest.bytes*110 || largest.copied*100 > smallest.copied*110 || largest.scanned*100 > smallest.scanned*110 {
				t.Errorf("paint work grew by more than 10%%, smallest %+v largest %+v", smallest, largest)
			}
		})
	}
}
