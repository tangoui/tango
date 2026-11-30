package main

import (
	"path/filepath"
	"testing"
)

func TestParseLaunchRole(t *testing.T) {
	for _, tc := range []struct {
		args []string
		exe  string
		role string
		arg  string
	}{
		{nil, "TrayOnlyDemo", "window", ""},
		{[]string{"window"}, "TrayOnlyDemo", "window", ""},
		{[]string{"daemon", "--open"}, "TrayOnlyDemo.exe", "daemon", "--open"},
		{nil, filepath.Join("Tray Only Demo.app", "Contents", "Helpers", "daemon.app", "Contents", "MacOS", "daemon"), "daemon", ""},
		{[]string{"--send"}, filepath.Join("daemon.app", "Contents", "MacOS", "daemon"), "daemon", "--send"},
	} {
		role, args := parseLaunchRole(tc.args, tc.exe)
		if role != tc.role || tc.arg == "" && len(args) != 0 || tc.arg != "" && (len(args) != 1 || args[0] != tc.arg) {
			t.Fatalf("parseLaunchRole(%q, %q) = %q %q, want %q %q", tc.args, tc.exe, role, args, tc.role, tc.arg)
		}
	}
}

func TestNotificationLaunchArguments(t *testing.T) {
	args := notificationArgs("daemon", "--clicked", "notice-1", "\x00窗")
	role, cmd := parseLaunchRole(args, "TrayOnlyDemo")
	id, data, ok := notificationTarget(cmd, "--clicked")
	if role != "daemon" || !ok || id != "notice-1" || data != "\x00窗" {
		t.Fatalf("forwarded click = %q %q %q %v", role, id, data, ok)
	}
	if _, _, ok := notificationTarget([]string{"--clicked", "notice-1", "?"}, "--clicked"); ok {
		t.Fatal("malformed payload was accepted")
	}
}
