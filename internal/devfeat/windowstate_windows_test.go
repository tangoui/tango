//go:build tango_dev && windows

package devfeat

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A reader holding the state file open (an editor, a virus scanner, a test
// polling it) makes replacing it fail for a moment on Windows. The write
// must still land once the reader closes the file.
func TestDevWriteFileWhileOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "windows.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(50*time.Millisecond, func() { reader.Close() })
	if err := devWriteFile(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "new" {
		t.Fatalf("file = %q, %v", data, err)
	}
}
