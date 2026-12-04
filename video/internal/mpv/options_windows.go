package mpv

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func OutputOptions(software bool) []Option {
	options := []Option{{Name: "ao", Value: "wasapi"}, {Name: "video-sync", Value: "audio"}}
	if !software {
		options = append(options, Option{Name: "profile", Value: "fast"})
	}
	return options
}

// OutputFileOptions uses fewer spare hardware surfaces for files on fixed
// drives. Streams keep mpv's automatic pool and its full network buffering.
func OutputFileOptions(source string, options []Option, software bool) []Option {
	if !software && fixedMediaFile(source) {
		return append(options, Option{Name: "hwdec-extra-frames", Value: "3"})
	}
	return options
}

func fixedMediaFile(source string) bool {
	if source == "-" || strings.Contains(source, "://") {
		return false
	}
	path, err := filepath.Abs(source)
	if err != nil || !fixedDrive(path) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || !fixedDrive(resolved) {
		return false
	}
	info, err := os.Stat(resolved)
	return err == nil && info.Mode().IsRegular()
}

func fixedDrive(path string) bool {
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' {
		return false
	}
	root, err := windows.UTF16PtrFromString(volume + `\`)
	return err == nil && windows.GetDriveType(root) == windows.DRIVE_FIXED
}
