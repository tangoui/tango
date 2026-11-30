//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/tangoui/tango/internal/platform"
)

func TestNotificationUserInfoData(t *testing.T) {
	if _, err := puregoNotificationFramework(); err != nil {
		t.Fatal(err)
	}
	withPool(func() {
		for _, data := range []string{"", "窗口\x00\xff"} {
			content := autorelease(alloc("UNMutableNotificationContent"))
			setNotificationData(content, data)
			if got := notificationData(content); got != data {
				t.Errorf("userInfo data = %q, want %q", got, data)
			}
		}
	})
}

func TestNotificationRemoveWhileAuthorizing(t *testing.T) {
	c := notificationCenterState{clicks: make(map[string]func())}
	for _, id := range []string{"first", "second"} {
		c.waitForAuthorization(platform.Notification{ID: id}, 0, nil)
	}
	c.forget("first")
	if c.waiting["first"] != nil || c.waiting["second"] == nil {
		t.Fatalf("single removal left wrong authorization queue: %v", c.waiting)
	}
	c.forgetAll()
	if len(c.waiting) != 0 {
		t.Fatal("bulk removal left a queued notification")
	}
}
