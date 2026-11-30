//go:build linux && !android

package linux

import "testing"

func TestNotifyCloseArgs(t *testing.T) {
	if got := notifyCloseArgs(41); got != "(uint32 41,)" {
		t.Fatalf("CloseNotification arguments = %q", got)
	}
}

func TestNotificationCleanup(t *testing.T) {
	native := nativeNotification{owner: ":1.52", id: 4}
	wrongOwner := nativeNotification{owner: ":1.53", id: 4}
	clicks := 0
	notifyEntries[native] = notificationEntry{id: "tango-1", click: func() { clicks++ }}
	t.Cleanup(func() { delete(notifyEntries, native) })
	handleNotifySignal(wrongOwner, "NotificationClosed")
	handleNotifySignal(native, "ActionInvoked")
	handleNotifySignal(native, "ActionInvoked")
	if clicks != 1 || notifyEntries[native].id != "tango-1" {
		t.Fatalf("clicks = %d, notification = %q", clicks, notifyEntries[native].id)
	}
	handleNotifySignal(native, "NotificationClosed")
	if _, ok := notifyEntries[native]; ok {
		t.Fatal("closed notification is still tracked")
	}
}
