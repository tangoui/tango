package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func init() {
	surveyWorkingSet = func() (uintptr, error) {
		var pm struct {
			size, faults               uint32
			peakWorkingSet, workingSet uintptr
			peakPaged, paged           uintptr
			peakNonPaged, nonPaged     uintptr
			pageFile, peakPageFile     uintptr
		}
		pm.size = uint32(unsafe.Sizeof(pm))
		proc := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
		ok, _, err := proc.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&pm)), uintptr(pm.size))
		if ok == 0 {
			return 0, err
		}
		return pm.workingSet, nil
	}
}
