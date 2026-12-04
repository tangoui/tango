package mpv

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func libraryPaths() []string {
	if exe, err := os.Executable(); err == nil {
		return []string{filepath.Join(filepath.Dir(exe), "libmpv-2.dll")}
	}
	return nil
}

func openLibrary(path string) (func(string) (uintptr, error), func(), error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	handle, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, nil, err
	}
	return func(name string) (uintptr, error) {
		return windows.GetProcAddress(handle, name)
	}, func() { _ = windows.FreeLibrary(handle) }, nil
}
