package main

import (
	"log"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	foregroundWindow = user32.NewProc("GetForegroundWindow")
	activeWindow     = user32.NewProc("GetActiveWindow")
	focusWindow      = user32.NewProc("GetFocus")
	windowPID        = user32.NewProc("GetWindowThreadProcessId")
)

func processCreation() int64 {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		log.Fatal(err)
	}
	return created.Nanoseconds()
}

func processHasFocus() bool {
	active, _, _ := activeWindow.Call()
	focus, _, _ := focusWindow.Call()
	fg, _, _ := foregroundWindow.Call()
	var pid uint32
	if fg != 0 {
		windowPID.Call(fg, uintptr(unsafe.Pointer(&pid)))
	}
	return active != 0 || focus != 0 || pid == uint32(os.Getpid())
}
