package notify_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/internal/platform"
	"github.com/tangoui/tango/internal/platform/fake/faketest"
	"github.com/tangoui/tango/sys/notify"
)

type click struct{ id, data string }

func readClick(t *testing.T, ch <-chan click, want click) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("click = %+v, want %+v", got, want)
		}
	case <-time.After(faketest.Timeout):
		t.Fatal("no click")
	}
}

func TestClickWithData(t *testing.T) {
	a, fb := faketest.Run(t, tango.Options{})
	got := make(chan click, 3)
	notify.OnClick(a, func(id string) { got <- click{id, ""} })
	notify.OnClickWithData(a, func(id, data string) {
		if !fb.IsMainThread() {
			t.Error("callback ran off main thread")
		}
		got <- click{id, data}
	})
	data := "会话\x00\xff"
	id, err := notify.Send(a, notify.Message{Title: "T", Data: data})
	if err != nil || !fb.ClickNotification(id) {
		t.Fatalf("send/click %q: %v", id, err)
	}
	readClick(t, got, click{id, ""})
	readClick(t, got, click{id, data})
	if len(got) != 0 {
		t.Fatal("duplicate click")
	}
	if shown := fb.Notifications(); len(shown) != 1 || shown[0].Data != data {
		t.Fatalf("backend notification = %+v", shown)
	}
}

func TestClickWithDataLaunch(t *testing.T) {
	for _, atReady := range []bool{false, true} {
		a, fb := faketest.NewApp(tango.Options{})
		got := make(chan click, 2)
		register := func() { notify.OnClickWithData(a, func(id, data string) { got <- click{id, data} }) }
		if atReady {
			a.OnReady(register)
		} else {
			register()
		}
		faketest.Start(t, a, fb)
		fb.AppEvent(platform.AppEvent{
			Kind: platform.AppNotificationOpened, Notification: "tango-old-2", NotificationData: "split-2",
		})
		fb.NotificationOpened("tango-legacy-1")
		readClick(t, got, click{"tango-old-2", "split-2"})
		readClick(t, got, click{"tango-legacy-1", ""})
	}
}

func TestClickWithDataAfterHandlerPanic(t *testing.T) {
	a, fb := faketest.Run(t, tango.Options{OnPanic: func(tango.Panic) bool { return true }})
	got := make(chan click, 1)
	notify.OnClickWithData(a, func(string, string) { panic("handler") })
	notify.OnClickWithData(a, func(id, data string) { got <- click{id, data} })
	id, err := notify.Send(a, notify.Message{Title: "T", Data: "split-3"})
	if err != nil || !fb.ClickNotification(id) {
		t.Fatalf("send/click %q: %v", id, err)
	}
	readClick(t, got, click{id, "split-3"})
}

func TestNotificationDataLimit(t *testing.T) {
	a, fb := faketest.Run(t, tango.Options{})
	for _, data := range []string{"", strings.Repeat("窗", 341) + "a"} {
		if _, err := notify.Send(a, notify.Message{Title: "T", Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	id, err := notify.Send(a, notify.Message{Title: "T", Data: strings.Repeat("窗", 342)})
	if err == nil || id != "" || len(fb.Notifications()) != 2 || notify.MaxDataBytes != 1024 {
		t.Fatalf("oversize send = %q, %v, delivered count = %d", id, err, len(fb.Notifications()))
	}
}

func TestRemoveDelivered(t *testing.T) {
	a, fb := faketest.Run(t, tango.Options{})
	first, err := notify.Send(a, notify.Message{Title: "first"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := notify.Send(a, notify.Message{Title: "second"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"unknown", first, first} {
		if err := notify.RemoveDelivered(a, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := notify.RemoveDelivered(a, ""); err == nil {
		t.Fatal("removing empty id succeeded")
	}
	if fb.ClickNotification(first) || !fb.ClickNotification(second) {
		t.Fatal("single removal changed the wrong notifications")
	}
	boom := errors.New("notification service unavailable")
	fb.SetNotifyErr(boom)
	if err := notify.RemoveDelivered(a, second); !errors.Is(err, boom) {
		t.Fatalf("backend error = %v", err)
	}
	fb.SetNotifyErr(nil)
	if err := notify.RemoveAllDelivered(a); err != nil || fb.ClickNotification(second) {
		t.Fatalf("remove all: %v", err)
	}
	minimal, _ := faketest.RunMinimal(t, tango.Options{})
	if err := notify.RemoveDelivered(minimal, first); !errors.Is(err, notify.ErrUnsupported) {
		t.Fatal(err)
	}
	a.Quit()
	<-fb.Done()
	if err := notify.RemoveAllDelivered(a); !errors.Is(err, tango.ErrNotRunning) {
		t.Fatal(err)
	}
}

func TestSendAndClick(t *testing.T) {
	a, fb := faketest.Run(t, tango.Options{})
	clicked := make(chan string, 1)
	notify.OnClick(a, func(id string) { clicked <- id })
	id, err := notify.Send(a, notify.Message{Title: "T", Subtitle: "S", Body: "B", Silent: true})
	if err != nil || !strings.HasPrefix(id, "tango-") {
		t.Fatalf("%q %v", id, err)
	}
	id2, _ := notify.Send(a, notify.Message{Title: "second"})
	if id2 == id {
		t.Fatal("ids must differ")
	}
	ns := fb.Notifications()
	if len(ns) != 2 || ns[0].ID != id || ns[0].Title != "T" || ns[0].Subtitle != "S" || ns[0].Body != "B" || !ns[0].Silent {
		t.Fatalf("%+v", ns)
	}
	if !fb.ClickNotification(id) {
		t.Fatal("click not delivered")
	}
	select {
	case got := <-clicked:
		if got != id {
			t.Fatalf("clicked %q", got)
		}
	case <-time.After(faketest.Timeout):
		t.Fatal("no click")
	}
}

// A click on a notification of an earlier run that launched the app
// reaches OnClick handlers registered before Run.
func TestLaunchClick(t *testing.T) {
	a, fb := faketest.NewApp(tango.Options{})
	clicked := make(chan string, 1)
	notify.OnClick(a, func(id string) { clicked <- id })
	faketest.Start(t, a, fb)
	fb.NotificationOpened("tango-old-1")
	select {
	case got := <-clicked:
		if got != "tango-old-1" {
			t.Fatalf("clicked %q", got)
		}
	case <-time.After(faketest.Timeout):
		t.Fatal("no launch click")
	}
}

// On a platform that cannot pump native events while the main thread
// waits, a main-thread request fails at once instead of hanging.
func TestPermissionNoNestedLoop(t *testing.T) {
	a, fb := faketest.NewApp(tango.Options{})
	fb.NoNestedLoop = true
	faketest.Start(t, a, fb)
	err := tango.Await(a, func() error { _, err := notify.RequestPermission(a); return err })
	if !errors.Is(err, tango.ErrNestedWait) {
		t.Fatal(err)
	}
	if _, err := notify.RequestPermission(a); err != nil { // off the main thread it works
		t.Fatal(err)
	}
}

func TestPermission(t *testing.T) {
	a, fb := faketest.NewApp(tango.Options{})
	fb.SetNotifyPermission(false, nil)
	faketest.Start(t, a, fb)
	ok, err := notify.RequestPermission(a)
	if ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	// From the main thread too (AwaitAsync pumps events).
	got := tango.Await(a, func() bool { ok, _ := notify.RequestPermission(a); return ok })
	if got || fb.NotifyPermissionRequests() != 2 {
		t.Fatalf("%v %d", got, fb.NotifyPermissionRequests())
	}
}

func TestErrors(t *testing.T) {
	a, fb := faketest.Run(t, tango.Options{})
	boom := errors.New("not bundled")
	fb.SetNotifyErr(boom)
	if _, err := notify.Send(a, notify.Message{Title: "x"}); err != boom {
		t.Fatal(err)
	}
	m, _ := faketest.RunMinimal(t, tango.Options{})
	if _, err := notify.Send(m, notify.Message{}); !errors.Is(err, notify.ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := notify.RequestPermission(m); !errors.Is(err, notify.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestAfterQuit(t *testing.T) {
	a, fb := faketest.NewApp(tango.Options{})
	a.Quit()
	_ = a.Run()
	<-fb.Done()
	if _, err := notify.Send(a, notify.Message{}); !errors.Is(err, tango.ErrNotRunning) {
		t.Fatal(err)
	}
	if _, err := notify.RequestPermission(a); !errors.Is(err, tango.ErrNotRunning) {
		t.Fatal(err)
	}
}
