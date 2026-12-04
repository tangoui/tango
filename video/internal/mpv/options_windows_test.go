package mpv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFixedMediaFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "video.mp4")
	if err := os.WriteFile(file, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if !fixedMediaFile(file) {
		t.Fatalf("regular file on fixed disk was excluded: %q", file)
	}
	for _, source := range []string{
		"-", "http://localhost/video.mp4", "https://example.org/stream.m3u8",
		"lavf://https://example.org/stream", `\\server\share\video.mp4`,
		`\\?\UNC\server\share\video.mp4`, `\\.\pipe\video`,
		dir, filepath.Join(dir, "missing.mp4"),
	} {
		if fixedMediaFile(source) {
			t.Errorf("classified %q as a fixed-disk file", source)
		}
	}
}
