package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango"
)

func TestLogDir(t *testing.T) {
	for _, tc := range []struct {
		goos, home, cache, state, want string
	}{
		{"windows", `C:\Users\a`, `C:\Users\a\AppData\Local`, "", filepath.Join(`C:\Users\a\AppData\Local`, "Tango Pinyin")},
		{"darwin", "/Users/a", "/Users/a/Library/Caches", "", "/Users/a/Library/Logs/Tango Pinyin"},
		{"linux", "/home/a", "/home/a/.cache", "/home/a/.st", "/home/a/.st/tango-pinyin"},
		{"linux", "/home/a", "/home/a/.cache", "", "/home/a/.local/state/tango-pinyin"},
		{"linux", "/home/a", "/home/a/.cache", "state", "/home/a/.local/state/tango-pinyin"},
		{"darwin", "", "", "", ""},
	} {
		if got := logDir(tc.goos, tc.home, tc.cache, tc.state); got != tc.want {
			t.Errorf("logDir(%s, %q, %q, %q) = %q, want %q", tc.goos, tc.home, tc.cache, tc.state, got, tc.want)
		}
	}
}

func TestAboutBounds(t *testing.T) {
	work := tango.Rect{X: 0, Y: 25, Width: 1440, Height: 875}
	got := aboutBounds(320, 120, work)
	want := tango.Rect{X: 560, Y: 25 + 875/4, Width: 320, Height: 120}
	if got != want {
		t.Fatalf("aboutBounds = %+v, want %+v", got, want)
	}
	// Larger than the work area: clamped inside it.
	if got := aboutBounds(2000, 2000, work); got != work {
		t.Fatalf("oversized aboutBounds = %+v, want %+v", got, work)
	}
}

func TestAboutText(t *testing.T) {
	title, body := aboutText("0.1.0")
	if title != "Tango Pinyin" || body != "版本 0.1.0 · Tango 输入法示例" {
		t.Fatalf("aboutText = %q, %q", title, body)
	}
	if _, body := aboutText(""); body != "Tango 输入法示例" {
		t.Fatalf("aboutText without version = %q", body)
	}
}

func TestAboutAutoHide(t *testing.T) {
	if aboutVisibleFor < 2*time.Second || aboutVisibleFor > 10*time.Second {
		t.Fatalf("aboutVisibleFor = %v", aboutVisibleFor)
	}
}

func TestVersionMatchesTanJSON(t *testing.T) {
	data, err := os.ReadFile("tan.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct{ Version string }
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Version != version {
		t.Fatalf("version = %q, tan.json has %q", version, cfg.Version)
	}
}
