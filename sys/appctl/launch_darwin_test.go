//go:build darwin && !ios

package appctl

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMainBundleFromExecutable(t *testing.T) {
	main := filepath.Join(t.TempDir(), "Moved App.app")
	other := filepath.Join(main, "Contents", "Resources", "other.app")
	for _, tc := range []struct{ exe, want string }{
		{filepath.Join(main, "Contents", "MacOS", "Main"), main},
		{filepath.Join(main, "Contents", "Helpers", "agent.app", "Contents", "MacOS", "agent"), main},
		{filepath.Join(other, "Contents", "MacOS", "other"), other},
		{filepath.Join(main, "not-bundled"), ""},
	} {
		got, err := mainBundleFromExecutable(tc.exe)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("mainBundleFromExecutable(%q) = %q, %v, want %q", tc.exe, got, err, tc.want)
		}
	}
}

func TestHelperBundleFromExecutable(t *testing.T) {
	main := filepath.Join(t.TempDir(), "Main App.app")
	helper := filepath.Join(main, "Contents", "Helpers", "daemon.app")
	if err := os.MkdirAll(helper, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, exe := range []string{
		filepath.Join(main, "Contents", "MacOS", "Main"),
		filepath.Join(helper, "Contents", "MacOS", "daemon"),
	} {
		got, err := helperBundleFromExecutable(exe, "daemon")
		if err != nil || got != helper {
			t.Fatalf("helperBundleFromExecutable(%q) = %q, %v", exe, got, err)
		}
		if _, err := helperBundleFromExecutable(exe, "absent"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("missing helper = %v", err)
		}
		if _, err := helperBundleFromExecutable(exe, "../daemon"); err == nil {
			t.Error("path traversal accepted")
		}
	}
}

func TestOpenBundleArguments(t *testing.T) {
	const bundle = "/Applications/A B.app"
	args := []string{"daemon", "id 2", "窗"}
	for _, tc := range []struct {
		helper, background bool
		flags              []string
	}{
		{false, false, []string{"-n"}},
		{true, false, []string{"-n", "-g"}},
		{false, true, []string{"-n", "-g", "--env", "TANGO_LAUNCH_BACKGROUND=1"}},
		{true, true, []string{"-n", "-g", "--env", "TANGO_LAUNCH_BACKGROUND=1"}},
	} {
		want := append(append(tc.flags, bundle, "--args"), args...)
		if got := openBundleArguments(bundle, tc.helper, tc.background, args); !slices.Equal(got, want) {
			t.Errorf("open arguments = %q, want %q", got, want)
		}
	}
	if got := openBundleArguments(bundle, true, false, nil); !slices.Equal(got, []string{"-n", "-g", bundle}) {
		t.Errorf("open without args = %q", got)
	}
}
