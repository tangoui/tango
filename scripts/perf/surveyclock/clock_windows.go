package surveyclock

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Go's Windows interrupt-time clock may report identical timestamps for
// several successive sub-millisecond frames. QPC includes scheduling waits
// and gives these probes the precision needed to record individual frames.
func init() {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	counter := kernel.NewProc("QueryPerformanceCounter")
	frequency := kernel.NewProc("QueryPerformanceFrequency")
	var hz int64
	if result, _, err := frequency.Call(uintptr(unsafe.Pointer(&hz))); result == 0 || hz <= 0 {
		panic(fmt.Sprintf("survey clock: QueryPerformanceFrequency: %v", err))
	}
	read := func() int64 {
		var ticks int64
		if result, _, err := counter.Call(uintptr(unsafe.Pointer(&ticks))); result == 0 {
			panic(fmt.Sprintf("survey clock: QueryPerformanceCounter: %v", err))
		}
		return ticks
	}
	origin, base := read(), time.Now().Round(0)
	now = func() time.Time {
		ticks := read() - origin
		elapsed := time.Duration(ticks/hz)*time.Second + time.Duration(ticks%hz*int64(time.Second)/hz)
		return base.Add(elapsed)
	}
}
