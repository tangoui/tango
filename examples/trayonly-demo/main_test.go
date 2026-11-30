package main

import (
	"slices"
	"testing"
)

func TestParseLaunchRole(t *testing.T) {
	for _, tc := range []struct {
		args []string
		role string
	}{
		{nil, "window"},
		{[]string{"window"}, "window"},
		{[]string{"daemon", "--open"}, "daemon"},
	} {
		if got, _ := parseLaunchRole(tc.args); got != tc.role {
			t.Fatalf("parseLaunchRole(%q) = %q, want %q", tc.args, got, tc.role)
		}
	}
}

func TestWindowLaunchArguments(t *testing.T) {
	exe := "/Applications/Tray Only.app/Contents/MacOS/trayonly"
	target := []string{"window", "--target", "notice 1", "8J-YgA"}
	got, err := macLaunchArguments(exe, target, true)
	want := []string{"-n", "-g", "--env", "TANGO_LAUNCH_BACKGROUND=1",
		"/Applications/Tray Only.app", "--args", "window", "--target", "notice 1", "8J-YgA"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("arguments = %q, %v, want %q", got, err, want)
	}
}

func TestNotificationLaunchArguments(t *testing.T) {
	args := notificationArgs("daemon", "--clicked", "notice-1", "\x00窗")
	role, cmd := parseLaunchRole(args)
	id, data, ok := notificationTarget(cmd, "--clicked")
	if role != "daemon" || !ok || id != "notice-1" || data != "\x00窗" {
		t.Fatalf("forwarded click = %q %q %q %v", role, id, data, ok)
	}
	if _, _, ok := notificationTarget([]string{"--clicked", "notice-1", "?"}, "--clicked"); ok {
		t.Fatal("malformed payload was accepted")
	}
}
