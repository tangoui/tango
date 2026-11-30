//go:build windows && (amd64 || arm64)

package windows

import "testing"

func TestToastTag(t *testing.T) {
	tag := toastTag("tango-1")
	if len(tag) != 16 || toastTag("tango-1") != tag || toastTag("tango-2") == tag {
		t.Fatalf("unstable or invalid toast tag %q", tag)
	}
}

func TestBalloonRetraction(t *testing.T) {
	for _, tc := range []struct {
		current, want string
		match         bool
	}{
		{"n1", "n1", true},
		{"n1", "n2", false},
		{"n1", "", true},
		{"", "", false},
	} {
		if got := matchesBalloon(tc.current, tc.want); got != tc.match {
			t.Fatalf("current=%q want=%q got=%t", tc.current, tc.want, got)
		}
	}
}
