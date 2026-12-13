package wintrace

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Enabled is fixed at process startup so ordinary frames need no clock reads.
var Enabled = os.Getenv("TANGO_FRAME_TRACE") == "windows"

var (
	kernel    = windows.NewLazySystemDLL("kernel32.dll")
	counter   = kernel.NewProc("QueryPerformanceCounter")
	frequency = func() int64 {
		if Enabled {
			var hz int64
			if ok, _, _ := kernel.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&hz))); ok != 0 {
				return hz
			}
		}
		return 0
	}()
)

// Stamp returns nanoseconds on the Windows performance counter clock.
func Stamp() int64 {
	if Enabled {
		var value int64
		if ok, _, _ := counter.Call(uintptr(unsafe.Pointer(&value))); ok != 0 {
			return CounterNS(value)
		}
	}
	return 0
}

// CounterNS converts a DXGI timestamp to the same clock as Stamp.
func CounterNS(value int64) int64 {
	if frequency == 0 {
		return 0
	}
	return value/frequency*1e9 + value%frequency*1e9/frequency
}
