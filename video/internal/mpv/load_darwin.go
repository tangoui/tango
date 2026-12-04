//go:build !ios

package mpv

import (
	"os"
	"path/filepath"
)

func libraryPaths() []string {
	var paths []string
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), "..", "Frameworks", "libmpv.2.dylib"))
	}
	return append(paths, "/opt/homebrew/lib/libmpv.2.dylib", "/usr/local/lib/libmpv.2.dylib")
}
